// Package recipe turns the choices for a resource into HCL.
//
// Generic works for any resource of any provider, from its schema. Kubernetes has
// extra recipes for common resources: fewer questions, good defaults, and links
// between the resources of the module.
package recipe

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terra-plus/terraplus/internal/build"
	"github.com/terra-plus/terraplus/internal/exit"
)

// Recipe is a resource with its choices made.
type Recipe interface {
	Type() string
	BlockLabel() string
	// File is the thematic file for this kind of resource.
	File() string
	// HCL generates the formatted block for a provider version and schema.
	HCL(version string, block *tfjson.SchemaBlock) ([]byte, error)
	// Summary explains the result, apart from what the provider requires.
	Summary(source, version string, block *tfjson.SchemaBlock) []string
}

// CheckLabel validates the block label against Terraform's rules.
func CheckLabel(s string) error {
	if !hclsyntax.ValidIdentifier(s) {
		return exit.Usagef("invalid label %q: use letters, digits, _ and -, not starting with a digit or hyphen", s)
	}
	return nil
}

// Generic is a resource or data source of any provider, filled in from its schema.
type Generic struct {
	Resource, Label string
	Settings        []build.Setting
	Data            bool   // a data source, which only reads
	Count, ForEach  string // expressions; at most one is set
}

func (g Generic) Type() string       { return g.Resource }
func (g Generic) BlockLabel() string { return g.Label }

// File names the file after the type without the provider: aws_s3_bucket goes to
// s3_bucket.tf. Data sources go to data_s3_bucket.tf, apart from the resource file.
func (g Generic) File() string {
	name := g.Resource
	if _, rest, ok := strings.Cut(name, "_"); ok && rest != "" {
		name = rest
	}
	if name == "override" || strings.HasSuffix(name, "_override") {
		name += "_resource" // Terraform gives *_override.tf another meaning
	}
	if g.Data {
		name = "data_" + name
	}
	return name + ".tf"
}

func (g Generic) HCL(_ string, block *tfjson.SchemaBlock) ([]byte, error) {
	if err := CheckLabel(g.Label); err != nil {
		return nil, err
	}
	f := hclwrite.NewEmptyFile()
	keyword := "resource"
	if g.Data {
		keyword = "data"
	}
	body := f.Body().AppendNewBlock(keyword, []string{g.Resource, g.Label}).Body()
	if err := build.Repeat(body, g.Count, g.ForEach); err != nil {
		return nil, err
	}
	if err := build.Write(body, block, g.Settings); err != nil {
		return nil, err
	}
	return hclwrite.Format(f.Bytes()), nil
}

func (g Generic) Summary(source, version string, block *tfjson.SchemaBlock) []string {
	out := []string{fmt.Sprintf("%q identifies the block in the module.", g.Label)}
	if g.Data {
		out = append(out, fmt.Sprintf("A data source only reads. Refer to it as data.%s.%s.", g.Resource, g.Label))
	}
	address := g.Resource + "." + g.Label
	if g.Data {
		address = "data." + address
	}
	switch {
	case g.Count != "":
		out = append(out, fmt.Sprintf("It has several instances. Refer to one as %s[0].", address))
	case g.ForEach != "":
		out = append(out, fmt.Sprintf("It has several instances. Refer to one as %s[\"key\"].", address))
	}
	if note := build.NullNote(block, g.Settings); note != "" {
		out = append(out, note)
	}
	return append(out, fmt.Sprintf("Generated from the schema of %s %s, which can omit rules. Check it with terraform validate.", source, version))
}

// Param is a choice of a recipe. Name is also the CLI flag.
type Param struct {
	Name, Title, Example string
	Default              string
	Required             bool     // must be given, because there is no default
	Doc                  string   // path in the schema that documents it
	Ref                  string   // the value is the label of a resource of this type
	Options              []string // closed list of values
	Check                func(string) error
}

// Entry is a key and value of a ConfigMap.
type Entry struct {
	Key, Value string
}

// Fixed is a resource with a reviewed recipe.
type Fixed struct {
	Kind    string
	Values  map[string]string // by Param.Name; empty values use the default
	Entries []Entry           // ConfigMap only
}

type definition struct {
	kind, file string
	params     []Param
	fields     []string // schema paths the recipe sets
	notes      []string
	write      func(Fixed, *hclwrite.Body)
	summary    func(Fixed) []string
}

// Kinds lists the types that have a recipe, in the order they refer to each other.
func Kinds() []string {
	out := make([]string, len(definitions))
	for i, d := range definitions {
		out[i] = d.kind
	}
	return out
}

func find(kind string) *definition {
	for i := range definitions {
		if definitions[i].kind == kind {
			return &definitions[i]
		}
	}
	return nil
}

// Has reports whether a type has a recipe.
func Has(kind string) bool { return find(kind) != nil }

// Params lists the choices of a recipe.
func Params(kind string) []Param {
	if d := find(kind); d != nil {
		return d.params
	}
	return nil
}

// Notes returns editorial text about a type, kept apart from what the schema says.
func Notes(kind string) []string {
	if d := find(kind); d != nil {
		return d.notes
	}
	return nil
}

// testedVersions lists the provider versions the recipes were validated against with
// terraform validate. Extend it only together with the integration test.
var testedVersions = []string{"3.6.0"}

// Tested reports whether the recipes were tested with a version of the provider.
func Tested(version string) bool { return slices.Contains(testedVersions, version) }

func (f Fixed) Type() string       { return f.Kind }
func (f Fixed) BlockLabel() string { return f.Values["label"] }
func (f Fixed) File() string       { return find(f.Kind).file }

// get returns a value or its default.
func (f Fixed) get(name string) string {
	if v := f.Values[name]; v != "" {
		return v
	}
	for _, p := range Params(f.Kind) {
		if p.Name == name {
			return p.Default
		}
	}
	return ""
}

func (f Fixed) number(name string) int64 {
	n, _ := strconv.ParseInt(f.get(name), 10, 64) // Validate has checked it
	return n
}

// MissingParams lists the required choices that were not made.
func (f Fixed) MissingParams() []string {
	var out []string
	for _, p := range Params(f.Kind) {
		if _, given := f.Values[p.Name]; p.Required && !given {
			out = append(out, p.Name)
		}
	}
	return out
}

func (f Fixed) Validate() error {
	params := Params(f.Kind)
	for name := range f.Values {
		if !slices.ContainsFunc(params, func(p Param) bool { return p.Name == name }) {
			return exit.Usagef("--%s does not apply to %s", name, f.Kind)
		}
	}
	if len(f.Entries) > 0 && f.Kind != ConfigMapType {
		return exit.Usagef("--entry does not apply to %s", f.Kind)
	}
	for _, p := range params {
		if v, given := f.Values[p.Name]; given || p.Required {
			if err := p.Validate(v); err != nil {
				return err
			}
		}
	}
	return checkEntries(f.Entries)
}

// Validate checks a value that was given for the choice.
func (p Param) Validate(v string) error {
	switch {
	case p.Ref != "":
		return CheckLabel(v)
	case len(p.Options) > 0 && !slices.Contains(p.Options, v):
		return exit.Usagef("invalid %s %q: use %s", p.Name, v, strings.Join(p.Options, ", "))
	case p.Check != nil:
		return p.Check(v)
	}
	return nil
}

func (f Fixed) HCL(version string, block *tfjson.SchemaBlock) ([]byte, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if !Tested(version) {
		return nil, exit.Failuref("the %s recipe was tested with hashicorp/kubernetes %s, and the module uses %s.\nGenerate it from the schema instead, giving the fields with --set. To see them: terraplus explain %s",
			f.Kind, strings.Join(testedVersions, ", "), version, f.Kind)
	}
	d := find(f.Kind)
	for _, path := range d.fields {
		if a := build.Attribute(block, path); a == nil || (!a.Optional && !a.Required) {
			return nil, exit.Failuref("the schema of %s has no configurable %s, which the recipe expects", f.Kind, path)
		}
	}
	file := hclwrite.NewEmptyFile()
	d.write(f, file.Body().AppendNewBlock("resource", []string{f.Kind, f.BlockLabel()}).Body())
	return hclwrite.Format(file.Bytes()), nil
}

func (f Fixed) Summary(source, version string, _ *tfjson.SchemaBlock) []string {
	out := []string{fmt.Sprintf("%q identifies the block in the module. %q is the name in the cluster.", f.BlockLabel(), f.get("name"))}
	out = append(out, find(f.Kind).summary(f)...)
	return append(out, fmt.Sprintf("Recipe tested with %s %s.", source, version))
}

var entryKey = regexp.MustCompile(`^[-._a-zA-Z0-9]{1,253}$`)

// ParseEntry reads KEY=VALUE. The value may be empty and may contain "=".
func ParseEntry(s string) (Entry, error) {
	key, value, ok := strings.Cut(s, "=")
	if !ok {
		return Entry{}, exit.Usagef("invalid entry %q: use KEY=VALUE", s)
	}
	e := Entry{key, value}
	return e, checkEntries([]Entry{e})
}

func checkEntries(entries []Entry) error {
	seen := map[string]bool{}
	for _, e := range entries {
		if !entryKey.MatchString(e.Key) || e.Key == "." || strings.HasPrefix(e.Key, "..") {
			return exit.Usagef("invalid entry key %q: use up to 253 letters, digits, -, _ and ., not starting with ..", e.Key)
		}
		if !utf8.ValidString(e.Value) {
			return exit.Usagef("the value of entry %q is not valid UTF-8 text", e.Key)
		}
		if seen[e.Key] {
			return exit.Usagef("entry %q was given more than once", e.Key)
		}
		seen[e.Key] = true
	}
	return nil
}
