package recipe

import (
	"fmt"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const NamespaceType = "kubernetes_namespace_v1"

var namespaceNotes = []string{
	"The label (--label) identifies the block inside the module. The name (--name) is the namespace's name in the cluster.",
	"The metadata block is required: terraform validate rejects the resource without it, although the schema does not say so.",
	"The provider accepts metadata without a name. The recipe asks for an explicit one by terraplus's own choice.",
	"Changing the name after applying makes Terraform replace the namespace. Check the plan first.",
}

// Namespace holds the choices of the kubernetes_namespace_v1 recipe.
type Namespace struct {
	Label, Name string
}

func (n Namespace) Type() string       { return NamespaceType }
func (n Namespace) BlockLabel() string { return n.Label }
func (n Namespace) File() string       { return "namespaces.tf" }
func (n Namespace) fields() []string   { return []string{"metadata.name"} }

// CheckNamespaceName validates the name against Kubernetes' rules.
func CheckNamespaceName(s string) error {
	if len(s) > 63 || !dnsLabel.MatchString(s) {
		return exit.Usagef("invalid namespace name %q: use up to 63 lowercase letters, digits and -, starting and ending with a letter or digit", s)
	}
	return nil
}

func (n Namespace) Validate() error {
	if err := CheckLabel(n.Label); err != nil {
		return err
	}
	return CheckNamespaceName(n.Name)
}

func (n Namespace) HCL() []byte {
	f := hclwrite.NewEmptyFile()
	f.Body().AppendNewBlock("resource", []string{NamespaceType, n.Label}).Body().
		AppendNewBlock("metadata", nil).Body().
		SetAttributeValue("name", cty.StringVal(n.Name))
	return hclwrite.Format(f.Bytes())
}

func (n Namespace) Summary() []string {
	return []string{
		identity(n.Label, n.Name),
		"The explicit name is terraplus's choice; the provider does not require it.",
	}
}

func identity(label, name string) string {
	return fmt.Sprintf("%q identifies the block in the module. %q is the name in the cluster.", label, name)
}
