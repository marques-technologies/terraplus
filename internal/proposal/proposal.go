// Package proposal decides what would be added to a module. The conflict rules live
// here so other interfaces can share them.
package proposal

import (
	"bytes"
	"context"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/module"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/write"
)

// Proposal is a change that can be shown and then written.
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

	module *module.Module
}

// Write creates the proposed file. It cancels if the module changed since New read it.
func (p *Proposal) Write() error {
	if p.Existing != nil {
		return nil
	}
	if p.Destination.Occupied {
		return exit.Conflictf("%s already exists. Nothing was written.", p.Destination.File)
	}
	now, err := module.Load(p.module.Dir)
	if err != nil {
		return err
	}
	if !now.Same(p.module) {
		return exit.Conflictf("the module changed while the preview was being prepared. Nothing was written. Run the command again.")
	}
	return write.Create(p.module.Dir, []write.File{{Name: p.Destination.File, Content: p.Content}})
}

// Namespaces lists the labels of the namespaces in dir that a reference can use.
func Namespaces(dir string) ([]string, error) {
	m, err := module.Load(dir)
	if err != nil {
		return nil, err
	}
	return namespaces(m), nil
}

func namespaces(m *module.Module) []string {
	var out []string
	for _, r := range m.Resources {
		if r.Type == recipe.NamespaceType && !r.Multiple {
			out = append(out, r.Name)
		}
	}
	return out
}

func checkNamespaceRef(m *module.Module, label string) error {
	ns, ok := m.Find(recipe.NamespaceType, label)
	if ok && ns.Multiple {
		return exit.Usagef("%s at %s uses count or for_each, and terraplus does not guess which instance to use", ns.Address(), ns.Pos)
	}
	if !ok {
		found := "none"
		if list := namespaces(m); len(list) > 0 {
			found = strings.Join(list, ", ")
		}
		return exit.Usagef("%s.%s is not declared in this module. Namespaces that can be used: %s", recipe.NamespaceType, label, found)
	}
	return nil
}

// New prepares the addition of a resource to the module in dir. Nothing is written.
func New(ctx context.Context, dir string, r recipe.Recipe, out string, run schema.Runner) (*Proposal, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	m, err := module.Load(dir)
	if err != nil {
		return nil, err
	}
	if err := m.CheckGeneration(); err != nil {
		return nil, err
	}
	if c, ok := r.(recipe.ConfigMap); ok && c.NamespaceRef != "" {
		if err := checkNamespaceRef(m, c.NamespaceRef); err != nil {
			return nil, err
		}
	}

	content := r.HCL()
	p := &Proposal{Address: r.Type() + "." + r.BlockLabel(), module: m}
	if old, ok := m.Find(r.Type(), r.BlockLabel()); ok {
		if !equivalent(old.Source, content) {
			return nil, exit.Conflictf("%s is already declared at %s with different content, or content that cannot be compared.\nNothing was changed. Use another --label or review the existing block.", p.Address, old.Pos)
		}
		p.Existing = &old.Pos
		return p, nil
	}
	if p.Destination, err = m.Destination(r.File(), out); err != nil {
		return nil, err
	}

	ix, err := schema.Load(ctx, dir, run)
	if err != nil {
		return nil, err
	}
	for _, e := range ix.Find(r.Type(), schema.Managed) {
		if e.Source != module.KubernetesSource {
			continue
		}
		if err := recipe.CheckSupport(r, e.Version, e.Block); err != nil {
			return nil, err
		}
		p.ProviderVersion = e.Version
	}
	if p.ProviderVersion == "" {
		return nil, exit.Failuref("the installed hashicorp/kubernetes provider does not offer %s", r.Type())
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
