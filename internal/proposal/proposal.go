// Package proposal decides what would be added to a module. The conflict rules live
// here so other interfaces can share them. Nothing is written.
package proposal

import (
	"bytes"
	"context"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/module"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
)

// Proposal is the result of a preview.
type Proposal struct {
	Address string
	// Existing means the module already declares an equivalent block. There is then no
	// destination or content.
	Existing        *module.Pos
	Destination     module.Destination
	Content         []byte
	ProviderVersion string
	// MissingProvider means the module has no provider "kubernetes" block.
	MissingProvider bool
}

// Namespace prepares the preview of a kubernetes_namespace_v1 for the module in dir.
func Namespace(ctx context.Context, dir string, n recipe.Namespace, out string, run schema.Runner) (*Proposal, error) {
	if err := n.Validate(); err != nil {
		return nil, err
	}
	m, err := module.Load(dir)
	if err != nil {
		return nil, err
	}
	if err := m.CheckGeneration(); err != nil {
		return nil, err
	}

	content := n.HCL()
	p := &Proposal{Address: recipe.NamespaceType + "." + n.Label}
	if old, ok := m.Find(recipe.NamespaceType, n.Label); ok {
		if !equivalent(old.Source, content) {
			return nil, exit.Conflictf("%s is already declared at %s with different content, or content that cannot be compared.\nNothing was changed. Use another --label or review the existing block.", p.Address, old.Pos)
		}
		p.Existing = &old.Pos
		return p, nil
	}
	if p.Destination, err = m.Destination(recipe.NamespaceFile, out); err != nil {
		return nil, err
	}

	ix, err := schema.Load(ctx, dir, run)
	if err != nil {
		return nil, err
	}
	for _, e := range ix.Find(recipe.NamespaceType, schema.Managed) {
		if e.Source != module.KubernetesSource {
			continue
		}
		if err := recipe.CheckNamespaceSupport(e.Version, e.Block); err != nil {
			return nil, err
		}
		p.ProviderVersion = e.Version
	}
	if p.ProviderVersion == "" {
		return nil, exit.Failuref("the installed hashicorp/kubernetes provider does not offer %s", recipe.NamespaceType)
	}

	if _, diags := hclsyntax.ParseConfig(content, p.Destination.File, hcl.InitialPos); diags.HasErrors() {
		return nil, exit.Failuref("the recipe generated invalid HCL: %s", diags.Error())
	}
	p.Content = content
	p.MissingProvider = !m.HasDefaultKubernetes()
	return p, nil
}

// equivalent accepts only blocks that are identical after in-memory formatting. Any
// difference, even a comment, counts as a conflict.
func equivalent(old, proposed []byte) bool {
	return bytes.Equal(bytes.TrimSpace(hclwrite.Format(old)), bytes.TrimSpace(proposed))
}
