package recipe

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const ConfigMapType = "kubernetes_config_map_v1"

const plainText = "Values are stored in plain text in the code, the state and the cluster. Do not put passwords, tokens or keys here."

var configMapNotes = []string{
	"The label (--label) identifies the block inside the module. The name (--name) is the ConfigMap's name in the cluster.",
	"--namespace-ref points at a kubernetes_namespace_v1 of the same module, so Terraform creates the namespace first.",
	"The provider accepts metadata without a name. The recipe asks for an explicit one by terraplus's own choice.",
	plainText,
}

// Entry is a key and value of a ConfigMap.
type Entry struct {
	Key, Value string
}

// ConfigMap holds the choices of the kubernetes_config_map_v1 recipe.
type ConfigMap struct {
	Label, Name string
	// NamespaceRef is the label of a namespace declared in the module, or "".
	NamespaceRef string
	Entries      []Entry
}

func (c ConfigMap) Type() string       { return ConfigMapType }
func (c ConfigMap) BlockLabel() string { return c.Label }
func (c ConfigMap) File() string       { return "configmaps.tf" }
func (c ConfigMap) fields() []string {
	return []string{"metadata.name", "metadata.namespace", "data"}
}

// CheckConfigMapName validates the name against Kubernetes' rules.
func CheckConfigMapName(s string) error {
	ok := len(s) <= 253
	for _, part := range strings.Split(s, ".") {
		ok = ok && dnsLabel.MatchString(part)
	}
	if !ok {
		return exit.Usagef("invalid ConfigMap name %q: use up to 253 lowercase letters, digits, - and ., with each part starting and ending with a letter or digit", s)
	}
	return nil
}

var entryKey = regexp.MustCompile(`^[-._a-zA-Z0-9]{1,253}$`)

// ParseEntry reads KEY=VALUE. The value may be empty and may contain "=".
func ParseEntry(s string) (Entry, error) {
	key, value, ok := strings.Cut(s, "=")
	if !ok {
		return Entry{}, exit.Usagef("invalid entry %q: use KEY=VALUE", s)
	}
	e := Entry{key, value}
	return e, e.check()
}

func (e Entry) check() error {
	if !entryKey.MatchString(e.Key) || e.Key == "." || strings.HasPrefix(e.Key, "..") {
		return exit.Usagef("invalid entry key %q: use up to 253 letters, digits, -, _ and ., not starting with ..", e.Key)
	}
	if !utf8.ValidString(e.Value) {
		return exit.Usagef("the value of entry %q is not valid UTF-8 text", e.Key)
	}
	return nil
}

func (c ConfigMap) Validate() error {
	if err := CheckLabel(c.Label); err != nil {
		return err
	}
	if err := CheckConfigMapName(c.Name); err != nil {
		return err
	}
	if c.NamespaceRef != "" {
		if err := CheckLabel(c.NamespaceRef); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, e := range c.Entries {
		if err := e.check(); err != nil {
			return err
		}
		if seen[e.Key] {
			return exit.Usagef("entry %q was given more than once", e.Key)
		}
		seen[e.Key] = true
	}
	return nil
}

func (c ConfigMap) HCL() []byte {
	f := hclwrite.NewEmptyFile()
	body := f.Body().AppendNewBlock("resource", []string{ConfigMapType, c.Label}).Body()
	metadata := body.AppendNewBlock("metadata", nil).Body()
	metadata.SetAttributeValue("name", cty.StringVal(c.Name))
	if c.NamespaceRef != "" {
		metadata.SetAttributeTraversal("namespace", hcl.Traversal{
			hcl.TraverseRoot{Name: NamespaceType},
			hcl.TraverseAttr{Name: c.NamespaceRef},
			hcl.TraverseAttr{Name: "metadata"},
			hcl.TraverseIndex{Key: cty.NumberIntVal(0)},
			hcl.TraverseAttr{Name: "name"},
		})
	}
	if len(c.Entries) > 0 {
		data := map[string]cty.Value{}
		for _, e := range c.Entries {
			data[e.Key] = cty.StringVal(e.Value)
		}
		body.AppendNewline()
		body.SetAttributeValue("data", cty.MapVal(data))
	}
	return hclwrite.Format(f.Bytes())
}

func (c ConfigMap) Summary() []string {
	out := []string{identity(c.Label, c.Name)}
	if c.NamespaceRef != "" {
		out = append(out, fmt.Sprintf("The namespace comes from %s.%s, so Terraform creates it first.", NamespaceType, c.NamespaceRef))
	} else {
		out = append(out, "Without --namespace-ref, the provider uses the \"default\" namespace.")
	}
	return append(out, plainText)
}
