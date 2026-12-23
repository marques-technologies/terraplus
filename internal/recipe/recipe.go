// Package recipe contains the reviewed recipes that generate HCL.
package recipe

import (
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/marques-technologies/terraplus/internal/exit"
)

// Recipe is a resource whose choices were already made.
type Recipe interface {
	Type() string
	BlockLabel() string
	// File is the thematic file for this kind of resource.
	File() string
	Validate() error
	// HCL generates the formatted block. Values go in as data, never as text.
	HCL() []byte
	// Summary explains the choices, apart from what the provider requires.
	Summary() []string
	// fields are the schema paths the recipe sets.
	fields() []string
}

// Types lists the resource types that have a recipe.
var Types = []string{ConfigMapType, NamespaceType}

// testedVersions lists the provider versions the recipes were validated against with
// terraform validate. Extend it only together with the integration test.
var testedVersions = []string{"3.6.0"}

// Tested reports whether the recipes were tested with a provider version.
func Tested(version string) bool { return slices.Contains(testedVersions, version) }

// TestedVersions is the list of tested versions, for messages.
func TestedVersions() string { return strings.Join(testedVersions, ", ") }

// Notes returns editorial text about a type, kept apart from what the schema says.
func Notes(typ string) []string {
	switch typ {
	case NamespaceType:
		return namespaceNotes
	case ConfigMapType:
		return configMapNotes
	}
	return nil
}

// CheckSupport checks that the version and schema are the tested combination.
func CheckSupport(r Recipe, version string, block *tfjson.SchemaBlock) error {
	if !Tested(version) {
		return exit.Failuref("the %s recipe was tested with hashicorp/kubernetes %s, and the module uses %s.\nYou can still look it up: terraplus explain %s",
			r.Type(), TestedVersions(), version, r.Type())
	}
	for _, path := range r.fields() {
		if !configurable(block, path) {
			return exit.Failuref("the schema of %s has no configurable %s, which the recipe expects", r.Type(), path)
		}
	}
	return nil
}

func configurable(b *tfjson.SchemaBlock, path string) bool {
	steps := strings.Split(path, ".")
	for _, s := range steps[:len(steps)-1] {
		nb := b.NestedBlocks[s]
		if nb == nil || nb.Block == nil {
			return false
		}
		b = nb.Block
	}
	a := b.Attributes[steps[len(steps)-1]]
	return a != nil && (a.Optional || a.Required)
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// CheckLabel validates the block label against Terraform's rules.
func CheckLabel(s string) error {
	if !hclsyntax.ValidIdentifier(s) {
		return exit.Usagef("invalid label %q: use letters, digits, _ and -, not starting with a digit or hyphen", s)
	}
	return nil
}
