// Package recipe contains the reviewed recipes that generate HCL.
package recipe

import (
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const NamespaceType = "kubernetes_namespace_v1"

// NamespaceFile is the thematic file for namespaces.
const NamespaceFile = "namespaces.tf"

// testedVersions lists the provider versions the recipe was validated against with
// terraform validate. Extend it only together with the integration test.
var testedVersions = []string{"3.6.0"}

// NamespaceNotes is editorial text, kept apart from what the schema says.
var NamespaceNotes = []string{
	"The label (--label) identifies the block inside the module. The name (--name) is the namespace's name in the cluster.",
	"The metadata block is required: terraform validate rejects the resource without it, although the schema does not say so.",
	"The provider accepts metadata without a name. The recipe asks for an explicit one by terraplus's own choice.",
	"Changing the name after applying makes Terraform replace the namespace. Check the plan first.",
}

// Namespace holds the choices of the kubernetes_namespace_v1 recipe.
type Namespace struct {
	Label, Name string
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// CheckLabel validates the block label against Terraform's rules.
func CheckLabel(s string) error {
	if !hclsyntax.ValidIdentifier(s) {
		return exit.Usagef("invalid label %q: use letters, digits, _ and -, not starting with a digit or hyphen", s)
	}
	return nil
}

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

// HCL generates the formatted block. Values go in as data, never as text.
func (n Namespace) HCL() []byte {
	f := hclwrite.NewEmptyFile()
	f.Body().AppendNewBlock("resource", []string{NamespaceType, n.Label}).Body().
		AppendNewBlock("metadata", nil).Body().
		SetAttributeValue("name", cty.StringVal(n.Name))
	return hclwrite.Format(f.Bytes())
}

// CheckNamespaceSupport checks that the version and schema are the tested combination.
func CheckNamespaceSupport(version string, block *tfjson.SchemaBlock) error {
	tested := false
	for _, v := range testedVersions {
		tested = tested || v == version
	}
	if !tested {
		return exit.Failuref("the %s recipe was tested with hashicorp/kubernetes %s, and the module uses %s.\nYou can still look it up: terraplus explain %s",
			NamespaceType, strings.Join(testedVersions, ", "), version, NamespaceType)
	}
	if md := block.NestedBlocks["metadata"]; md != nil && md.Block != nil {
		if a := md.Block.Attributes["name"]; a != nil && (a.Optional || a.Required) {
			return nil
		}
	}
	return exit.Failuref("the schema of %s has no configurable metadata.name, which the recipe expects", NamespaceType)
}
