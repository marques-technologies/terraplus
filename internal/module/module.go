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
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const (
	KubernetesSource = "registry.terraform.io/hashicorp/kubernetes"
	mainFile         = "main.tf"
	lockFile         = ".terraform.lock.hcl"
)

// Pos points at a place in a module file.
type Pos struct {
	File string
	Line int
}

func (p Pos) String() string { return fmt.Sprintf("%s:%d", p.File, p.Line) }

// Resource is a managed resource declared in the module.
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
	Requirements []Requirement
	Providers    []Provider
	hasCalls     bool
	unsupported  []string
	fingerprint  hash.Hash
}

// Load reads every configuration file in dir. Syntax errors stop the read;
// unsupported structures are reported later by CheckGeneration.
func Load(dir string) (*Module, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, exit.Failuref("could not read the module: %v", err)
	}
	m := &Module{Dir: dir, fingerprint: sha256.New()}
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

// Same reports whether both inventories read the same files with the same content.
func (m *Module) Same(other *Module) bool {
	return bytes.Equal(m.fingerprint.Sum(nil), other.fingerprint.Sum(nil))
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
		case b.Type == "module":
			m.hasCalls = true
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
	for _, r := range m.Resources {
		if r.Type == typ && r.Name == name {
			return r, true
		}
	}
	return Resource{}, false
}

// CheckGeneration rejects modules outside the scope of generation: overrides, JSON,
// Kubernetes provider aliases, or a missing requirement.
func (m *Module) CheckGeneration() error {
	problems := append([]string(nil), m.unsupported...)
	var found *Requirement
	for i, r := range m.Requirements {
		switch {
		case r.LocalName == "kubernetes" && r.Source != KubernetesSource:
			problems = append(problems, fmt.Sprintf("%s: the local name \"kubernetes\" points at %s", r.Pos, r.Source))
		case r.LocalName == "kubernetes" && found != nil:
			problems = append(problems, fmt.Sprintf("%s: duplicate Kubernetes provider requirement", r.Pos))
		case r.LocalName == "kubernetes":
			found = &m.Requirements[i]
			if r.Aliases {
				problems = append(problems, fmt.Sprintf("%s: configuration_aliases on the Kubernetes provider", r.Pos))
			}
		case r.Source == KubernetesSource:
			problems = append(problems, fmt.Sprintf("%s: Kubernetes provider under another local name (%q)", r.Pos, r.LocalName))
		}
	}
	defaults := 0
	for _, p := range m.Providers {
		if p.LocalName != "kubernetes" {
			continue
		}
		if p.Alias {
			problems = append(problems, fmt.Sprintf("%s: aliased Kubernetes provider", p.Pos))
			continue
		}
		if defaults++; defaults > 1 {
			problems = append(problems, fmt.Sprintf("%s: duplicate default Kubernetes provider", p.Pos))
		}
	}
	if len(problems) > 0 {
		return exit.Failuref("this module uses structures that generation does not support yet:\n  - %s",
			strings.Join(problems, "\n  - "))
	}
	if found == nil {
		return exit.Failuref(`the module does not declare the Kubernetes provider in required_providers.
Suggestion to review and add to the terraform block by hand:

  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "3.6.0"
    }
  }

Then run terraform init.`)
	}
	return nil
}

// HasDefaultKubernetes reports whether there is a provider "kubernetes" block without an alias.
func (m *Module) HasDefaultKubernetes() bool {
	for _, p := range m.Providers {
		if p.LocalName == "kubernetes" && !p.Alias {
			return true
		}
	}
	return false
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
