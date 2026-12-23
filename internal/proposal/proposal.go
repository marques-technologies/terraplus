// Package proposal decides what would be added to a module. The conflict rules live
// here so other interfaces can share them.
package proposal

import (
	"bytes"
	"context"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/module"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/write"
)

// Target is a module ready to receive a resource of one type.
type Target struct {
	Module *module.Module
	Entry  schema.Entry
}

// Open reads the module in dir and the schema of a resource type.
func Open(ctx context.Context, dir, resourceType string, run schema.Runner) (*Target, error) {
	m, err := module.Load(dir)
	if err != nil {
		return nil, err
	}
	source, err := m.ProviderFor(resourceType)
	if err != nil {
		return nil, err
	}
	ix, err := schema.Load(ctx, dir, run)
	if err != nil {
		return nil, err
	}
	for _, e := range ix.Find(resourceType, schema.Managed) {
		if e.Source == source {
			return &Target{m, e}, nil
		}
	}
	return nil, exit.Usagef("%s does not exist as a resource in %s, as installed in this module. Try terraplus search.",
		resourceType, strings.TrimPrefix(source, module.Registry))
}

// UsesRecipe reports whether the type has a reviewed recipe for this provider.
func (t *Target) UsesRecipe() bool {
	return t.Entry.Source == module.KubernetesSource && recipe.Has(t.Entry.Type)
}

// Proposal is a change that can be shown and then written.
type Proposal struct {
	Address string
	// Existing means the module already declares an equivalent block. There is then no
	// destination or content.
	Existing    *module.Pos
	Destination module.Destination
	// Alternative is a free file name to suggest when the destination is occupied.
	Alternative string
	Content     []byte
	Summary     []string
	// MissingProvider is the local name of a provider without a configuration block.
	MissingProvider string

	module *module.Module
}

// Add prepares the addition of a resource. Nothing is written.
func (t *Target) Add(r recipe.Recipe, out string) (*Proposal, error) {
	m := t.Module
	content, err := r.HCL(t.Entry.Version, t.Entry.Block)
	if err != nil {
		return nil, err
	}
	if err := m.CheckReferences(content); err != nil {
		return nil, err
	}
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
	if p.Destination.Occupied {
		alternative := strings.TrimSuffix(r.File(), ".tf") + "_" + r.BlockLabel() + ".tf"
		if d, err := m.Destination(r.File(), alternative); err == nil {
			p.Alternative = d.File
		}
	}
	p.Content = content
	p.Summary = r.Summary(strings.TrimPrefix(t.Entry.Source, module.Registry), t.Entry.Version)
	if local := module.LocalName(r.Type()); !m.HasDefaultProvider(local) {
		p.MissingProvider = local
	}
	return p, nil
}

// Write creates the proposed file. It cancels if the module changed since Open read it.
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

// equivalent accepts only blocks that are identical after in-memory formatting. Any
// difference, even a comment, counts as a conflict.
func equivalent(old, proposed []byte) bool {
	return bytes.Equal(bytes.TrimSpace(hclwrite.Format(old)), bytes.TrimSpace(proposed))
}
