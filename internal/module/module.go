// Package module reads the declarations at the top level of a Terraform module.
// It never walks subdirectories and never changes files.
package module

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const (
	KubernetesSource = Registry + "hashicorp/kubernetes"
	// Registry is the default registry, which sources usually leave out.
	Registry = "registry.terraform.io/"
	mainFile = "main.tf"
	lockFile = ".terraform.lock.hcl"
)

// Pos points at a place in a module file.
type Pos struct {
	File string
	Line int
}

func (p Pos) String() string { return fmt.Sprintf("%s:%d", p.File, p.Line) }

// Resource is a resource or data source declared in the module.
type Resource struct {
	Type, Name string
	Pos        Pos
	Source     []byte // exact bytes of the block
	Multiple   bool   // uses count or for_each
}

func (r Resource) Address() string { return r.Type + "." + r.Name }

// Requirement is a required_providers entry.
type Requirement struct {
	LocalName string
	Source    string // full address, lowercase
	Aliases   bool   // uses configuration_aliases
	Pos       Pos
}

// Provider is a provider block.
type Provider struct {
	LocalName string
	Alias     bool
	Pos       Pos
}

// Module is the inventory of a directory's declarations.
type Module struct {
	Dir          string
	Resources    []Resource
	DataSources  []Resource
	Requirements []Requirement
	Providers    []Provider
	hasCalls     bool
	unsupported  []string
	declared     map[string]bool // var.x, local.x, module.x, data.t.x
	fingerprint  hash.Hash
	planned      map[string]bool // files added by Plan, which do not exist
}

// Load reads every configuration file in dir. Syntax errors stop the read;
// unsupported structures are reported later by CheckGeneration.
func Load(dir string) (*Module, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, exit.Failuref("could not read the module: %v", err)
	}
	m := &Module{Dir: dir, fingerprint: sha256.New(), declared: map[string]bool{}, planned: map[string]bool{}}
	if lock, err := os.ReadFile(filepath.Join(dir, lockFile)); err == nil {
		m.record(lockFile, lock)
	}
	for _, e := range entries {
		name := e.Name()
		if ignored(name) {
			continue
		}
		switch {
		case strings.HasSuffix(name, ".tf.json"):
			m.unsupported = append(m.unsupported, name+": JSON configuration")
		case !strings.HasSuffix(name, ".tf"):
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Stat(path) // follows links: Terraform reads the target too
		if err != nil {
			return nil, exit.Failuref("could not read %s: %v", name, err)
		}
		if info.IsDir() {
			continue
		}
		if isOverride(name) {
			m.unsupported = append(m.unsupported, name+": override file")
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, exit.Failuref("could not read %s: %v", name, err)
		}
		m.record(name, src)
		if strings.HasSuffix(name, ".json") {
			continue
		}
		if err := m.addFile(name, src); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *Module) record(name string, content []byte) {
	fmt.Fprintf(m.fingerprint, "%q %d\n", name, len(content))
	m.fingerprint.Write(content)
}

// Plan counts a file that was not created as part of the module, so that later
// previews can refer to it. Only this inventory changes.
func (m *Module) Plan(name string, content []byte) error {
	m.planned[name] = true
	return m.addFile(name, content)
}

// Same reports whether both inventories read the same files with the same content.
// One with planned files matches nothing on disk.
func (m *Module) Same(other *Module) bool {
	return len(m.planned)+len(other.planned) == 0 && bytes.Equal(m.fingerprint.Sum(nil), other.fingerprint.Sum(nil))
}

func (m *Module) addFile(name string, src []byte) error {
	f, diags := hclsyntax.ParseConfig(src, name, hcl.InitialPos)
	if diags.HasErrors() {
		return exit.Failuref("invalid syntax in the module: %s", diags.Error())
	}
	for _, b := range f.Body.(*hclsyntax.Body).Blocks {
		pos := Pos{name, b.TypeRange.Start.Line}
		switch {
		case b.Type == "resource" && len(b.Labels) == 2:
			_, count := b.Body.Attributes["count"]
			_, forEach := b.Body.Attributes["for_each"]
			m.Resources = append(m.Resources, Resource{
				Type:     b.Labels[0],
				Name:     b.Labels[1],
				Pos:      pos,
				Source:   src[b.TypeRange.Start.Byte:b.CloseBraceRange.End.Byte],
				Multiple: count || forEach,
			})
		case b.Type == "module" && len(b.Labels) == 1:
			m.hasCalls = true
			m.declared["module."+b.Labels[0]] = true
		case b.Type == "variable" && len(b.Labels) == 1:
			m.declared["var."+b.Labels[0]] = true
		case b.Type == "data" && len(b.Labels) == 2:
			_, count := b.Body.Attributes["count"]
			_, forEach := b.Body.Attributes["for_each"]
			m.declared["data."+b.Labels[0]+"."+b.Labels[1]] = true
			m.DataSources = append(m.DataSources, Resource{
				Type:     b.Labels[0],
				Name:     b.Labels[1],
				Pos:      pos,
				Source:   src[b.TypeRange.Start.Byte:b.CloseBraceRange.End.Byte],
				Multiple: count || forEach,
			})
		case b.Type == "locals":
			for name := range b.Body.Attributes {
				m.declared["local."+name] = true
			}
		case b.Type == "provider" && len(b.Labels) == 1:
			_, alias := b.Body.Attributes["alias"]
			m.Providers = append(m.Providers, Provider{b.Labels[0], alias, pos})
		case b.Type == "terraform":
			for _, inner := range b.Body.Blocks {
				if inner.Type != "required_providers" {
					continue
				}
				for _, attr := range inner.Body.Attributes {
					req, err := requirement(name, attr)
					if err != nil {
						return err
					}
					m.Requirements = append(m.Requirements, req)
				}
			}
		}
	}
	return nil
}

func requirement(file string, attr *hclsyntax.Attribute) (Requirement, error) {
	r := Requirement{
		LocalName: attr.Name,
		Source:    NormalizeSource("hashicorp/" + attr.Name), // Terraform's default without source
		Pos:       Pos{file, attr.NameRange.Start.Line},
	}
	obj, ok := attr.Expr.(*hclsyntax.ObjectConsExpr)
	if !ok {
		return r, nil // legacy form: name = "version"
	}
	for _, item := range obj.Items {
		key, diags := item.KeyExpr.Value(nil)
		if diags.HasErrors() || key.Type() != cty.String {
			continue
		}
		switch key.AsString() {
		case "configuration_aliases":
			r.Aliases = true
		case "source":
			v, diags := item.ValueExpr.Value(nil)
			if diags.HasErrors() || v.IsNull() || v.Type() != cty.String {
				return r, exit.Failuref("%s: the source of provider %q must be a literal string", r.Pos, attr.Name)
			}
			r.Source = NormalizeSource(v.AsString())
		}
	}
	return r, nil
}

// NormalizeSource completes a provider address with the default registry.
func NormalizeSource(s string) string {
	s = strings.ToLower(s)
	switch strings.Count(s, "/") {
	case 0:
		return "registry.terraform.io/hashicorp/" + s
	case 1:
		return "registry.terraform.io/" + s
	}
	return s
}

// Find returns the resource with the given address, if declared.
func (m *Module) Find(typ, name string) (Resource, bool) {
	return find(m.Resources, typ, name)
}

// FindData is Find for data sources.
func (m *Module) FindData(typ, name string) (Resource, bool) {
	return find(m.DataSources, typ, name)
}

func find(list []Resource, typ, name string) (Resource, bool) {
	for _, r := range list {
		if r.Type == typ && r.Name == name {
			return r, true
		}
	}
	return Resource{}, false
}

// LocalName is the provider name that Terraform infers from a resource type.
func LocalName(resourceType string) string {
	name, _, _ := strings.Cut(resourceType, "_")
	return name
}

// ProviderFor returns the source of the provider that a new resource of this type
// would use. It rejects modules outside the scope of generation: overrides, JSON,
// aliases without a default provider, or a missing requirement.
func (m *Module) ProviderFor(resourceType string) (string, error) {
	local := LocalName(resourceType)
	if local == "terraform" {
		return "", exit.Usagef("%s belongs to the provider built into Terraform, which is not supported yet", resourceType)
	}
	problems := append([]string(nil), m.unsupported...)
	var found *Requirement
	for i, r := range m.Requirements {
		if r.LocalName != local {
			continue
		}
		if found != nil {
			problems = append(problems, fmt.Sprintf("%s: duplicate requirement for provider %q", r.Pos, local))
			continue
		}
		found = &m.Requirements[i]
	}
	defaults, alias := 0, ""
	if found != nil && found.Aliases {
		alias = found.Pos.String()
	}
	for _, p := range m.Providers {
		switch {
		case p.LocalName != local:
		case p.Alias:
			alias = p.Pos.String()
		default:
			if defaults++; defaults > 1 {
				problems = append(problems, fmt.Sprintf("%s: duplicate default provider %q", p.Pos, local))
			}
		}
	}
	if alias != "" && defaults == 0 {
		problems = append(problems, fmt.Sprintf("%s: provider %q is aliased and has no default configuration", alias, local))
	}
	if len(problems) > 0 {
		return "", exit.Failuref("this module uses structures that generation does not support yet:\n  - %s",
			strings.Join(problems, "\n  - "))
	}
	if found == nil {
		return "", exit.Failuref(`the module does not declare the provider %[1]q in required_providers.
Suggestion to review and add to the terraform block by hand:

  required_providers {
    %[1]s = {
      source  = "hashicorp/%[1]s"
      version = "X.Y.Z"
    }
  }

Check the source and pick a version at https://registry.terraform.io/browse/providers. Then run terraform init.`, local)
	}
	return found.Source, nil
}

// HasDefaultProvider reports whether there is a provider block without an alias.
func (m *Module) HasDefaultProvider(local string) bool {
	for _, p := range m.Providers {
		if p.LocalName == local && !p.Alias {
			return true
		}
	}
	return false
}

// Labels lists the resources of a type that have a single instance.
func (m *Module) Labels(resourceType string) []string {
	var out []string
	for _, r := range m.Resources {
		if r.Type == resourceType && !r.Multiple {
			out = append(out, r.Name)
		}
	}
	return out
}

// CheckReferences rejects references in HCL to things the module does not declare, and
// count or each outside a block that has the matching argument.
func (m *Module) CheckReferences(content []byte) error {
	f, diags := hclsyntax.ParseConfig(content, "", hcl.InitialPos)
	if diags.HasErrors() {
		return exit.Failuref("the generated HCL is invalid: %s", diags.Error())
	}
	var first *hclsyntax.ScopeTraversalExpr
	var found error
	for _, b := range f.Body.(*hclsyntax.Body).Blocks {
		count, forEach := b.Body.Attributes["count"], b.Body.Attributes["for_each"]
		hclsyntax.VisitAll(b.Body, func(n hclsyntax.Node) hcl.Diagnostics {
			// A for expression defines its own names, so leave those to terraform validate.
			e, ok := n.(*hclsyntax.ScopeTraversalExpr)
			if !ok {
				return nil
			}
			at := e.Range().Start.Byte
			// count and for_each are decided before there are instances.
			meta := within(count, at) || within(forEach, at)
			var err error
			switch root := e.Traversal.RootName(); {
			case root == "count" && (count == nil || meta):
				err = exit.Usagef("count is only available in the fields of a block with count: use --count")
			case root == "each" && (forEach == nil || meta):
				err = exit.Usagef("each is only available in the fields of a block with for_each: use --for-each")
			default:
				err = m.checkReference(e.Traversal)
			}
			// Attributes are visited in any order: report the first one in the file.
			if err != nil && (first == nil || at < first.Range().Start.Byte) {
				first, found = e, err
			}
			return nil
		})
	}
	return found
}

func within(a *hclsyntax.Attribute, at int) bool {
	return a != nil && at >= a.SrcRange.Start.Byte && at < a.SrcRange.End.Byte
}

func (m *Module) checkReference(t hcl.Traversal) error {
	part := func(i int) string {
		if i < len(t) {
			if a, ok := t[i].(hcl.TraverseAttr); ok {
				return a.Name
			}
		}
		return ""
	}
	root := t.RootName()
	address := root + "." + part(1)
	switch root {
	case "path", "terraform", "count", "each":
		return nil
	case "self":
		return exit.Usagef("self is not available here")
	case "var", "local", "module":
	case "data":
		address += "." + part(2)
		if r, ok := m.FindData(part(1), part(2)); ok {
			return oneInstance(r, "data."+r.Address(), t, 3)
		}
	default:
		if !strings.Contains(root, "_") && len(t) < 3 {
			return nil // a name of a for expression; terraform validate checks it
		}
		if r, ok := m.Find(root, part(1)); ok {
			return oneInstance(r, r.Address(), t, 2)
		}
		found := "none"
		if list := m.Labels(root); len(list) > 0 {
			found = strings.Join(list, ", ")
		}
		return exit.Usagef("%s is not declared in this module. Resources of that type that can be used: %s", address, found)
	}
	if !m.declared[address] {
		return exit.Usagef("%s is not declared in this module", address)
	}
	return nil
}

// oneInstance rejects reading an attribute of a block with several instances without
// saying which one. next is the position after the address.
func oneInstance(r Resource, address string, t hcl.Traversal, next int) error {
	if _, indexed := at(t, next).(hcl.TraverseIndex); r.Multiple && len(t) > next && !indexed {
		return exit.Usagef("%[1]s at %[2]s uses count or for_each, and terraplus does not guess which instance to use: give one, as %[1]s[0] or %[1]s[\"key\"]", address, r.Pos)
	}
	return nil
}

func at(t hcl.Traversal, i int) hcl.Traverser {
	if i < len(t) {
		return t[i]
	}
	return nil
}

// Destination is the file chosen for a new block.
type Destination struct {
	File     string
	Occupied bool // the file already exists and will not be changed
}

// Destination picks the file for a new resource. The first addition to a module with
// no resources and no module calls uses main.tf when it is free. Later ones use the
// thematic file. An explicit --out must be free.
func (m *Module) Destination(thematic, out string) (Destination, error) {
	if out != "" {
		if err := checkOut(out); err != nil {
			return Destination{}, err
		}
		occupied, err := m.exists(out)
		if err != nil {
			return Destination{}, err
		}
		if occupied {
			return Destination{}, exit.Conflictf("%s already exists and will not be changed. Pick another name for --out.", out)
		}
		return Destination{File: out}, nil
	}
	if len(m.Resources) == 0 && !m.hasCalls {
		occupied, err := m.exists(mainFile)
		if err != nil {
			return Destination{}, err
		}
		if !occupied {
			return Destination{File: mainFile}, nil
		}
	}
	occupied, err := m.exists(thematic)
	return Destination{File: thematic, Occupied: occupied}, err
}

// exists uses Lstat: a symbolic link, even a broken one, occupies the name.
func (m *Module) exists(name string) (bool, error) {
	if m.planned[name] {
		return true, nil
	}
	_, err := os.Lstat(filepath.Join(m.Dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, exit.Failuref("could not check %s: %v", name, err)
	}
	return true, nil
}

func checkOut(out string) error {
	switch {
	case strings.ContainsAny(out, `/\`):
		return exit.Usagef("--out %q: give only a file name, without directories", out)
	case !strings.HasSuffix(out, ".tf"):
		return exit.Usagef("--out %q: the name must end in .tf", out)
	case ignored(out):
		return exit.Usagef("--out %q: hidden or temporary names are not accepted", out)
	case isOverride(out):
		return exit.Usagef("--out %q: override files are not accepted", out)
	}
	for _, r := range out {
		if r < ' ' || r == 0x7f {
			return exit.Usagef("--out %q: the name contains control characters", out)
		}
	}
	return nil
}

// ignored follows Terraform's rule for hidden and editor files.
func ignored(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~") ||
		(strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#"))
}

func isOverride(name string) bool {
	base := strings.TrimSuffix(name, ".tf")
	return base == "override" || strings.HasSuffix(base, "_override")
}

// ShortSource drops the default registry from a provider address.
func ShortSource(s string) string { return strings.TrimPrefix(s, Registry) }
