// Package proposal decides what would be added to a module. The conflict rules live
// here so other interfaces can share them.
package proposal

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/module"
	"github.com/terra-plus/terraplus/internal/recipe"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/write"
)

// Target is a module ready to receive a resource or data source of one type.
type Target struct {
	Module *module.Module
	Entry  schema.Entry
}

// Open reads the module in dir and the schema of a type, which load provides.
func Open(ctx context.Context, dir string, kind schema.Kind, resourceType string, load func(context.Context) (*schema.Index, error)) (*Target, error) {
	m, err := module.Load(dir)
	if err != nil {
		return nil, err
	}
	return OpenIn(ctx, m, kind, resourceType, load)
}

// OpenIn is Open for a module that was already read, which can hold planned resources.
func OpenIn(ctx context.Context, m *module.Module, kind schema.Kind, resourceType string, load func(context.Context) (*schema.Index, error)) (*Target, error) {
	source, err := m.ProviderFor(resourceType)
	if err != nil {
		return nil, err
	}
	ix, err := load(ctx)
	if err != nil {
		return nil, err
	}
	offered := func(kind schema.Kind) (schema.Entry, bool) {
		for _, e := range ix.Find(resourceType, kind) {
			if e.Source == source {
				return e, true
			}
		}
		return schema.Entry{}, false
	}
	if e, ok := offered(kind); ok {
		return &Target{m, e}, nil
	}
	hint, other := "Try terraplus search.", schema.Data
	if kind == schema.Data {
		other = schema.Managed
	}
	if _, ok := offered(other); ok {
		hint = "It is a data source: use --data (data: true over MCP)."
		if other == schema.Managed {
			hint = "It is a resource: remove --data (data: true over MCP)."
		}
	}
	return nil, exit.Usagef("%s does not exist as a %s in %s, as installed in this module. %s",
		resourceType, kind, strings.TrimPrefix(source, module.Registry), hint)
}

// UsesRecipe reports whether the type has a reviewed recipe for this provider.
func (t *Target) UsesRecipe() bool {
	return t.Entry.Kind == schema.Managed && t.Entry.Source == module.KubernetesSource && recipe.Has(t.Entry.Type)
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

// Add prepares the addition of a resource or data source. Nothing is written.
func (t *Target) Add(r recipe.Recipe, out string) (*Proposal, error) {
	m := t.Module
	address, find := r.Type()+"."+r.BlockLabel(), m.Find
	if t.Entry.Kind == schema.Data {
		g, ok := r.(recipe.Generic)
		if !ok {
			return nil, exit.Failuref("%s has no recipe as a data source", r.Type())
		}
		g.Data = true
		r, address, find = g, "data."+address, m.FindData
	}
	content, err := r.HCL(t.Entry.Version, t.Entry.Block)
	if err != nil {
		return nil, err
	}
	if err := m.CheckReferences(content); err != nil {
		return nil, err
	}
	p := &Proposal{Address: address, module: m}
	if old, ok := find(r.Type(), r.BlockLabel()); ok {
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
	p.Summary = r.Summary(strings.TrimPrefix(t.Entry.Source, module.Registry), t.Entry.Version, t.Entry.Block)
	if local := module.LocalName(r.Type()); !m.HasDefaultProvider(local) {
		p.MissingProvider = local
	}
	return p, nil
}

// Plan counts the resource as part of the module for the next proposals in it, as if its
// file had been created. It refuses what Write would refuse.
func (p *Proposal) Plan() error {
	if p.Existing != nil {
		return nil
	}
	if p.Destination.Occupied {
		if p.Alternative != "" {
			return exit.Conflictf("%s already exists and will not be changed. Use --out %s.", p.Destination.File, p.Alternative)
		}
		return exit.Conflictf("%s already exists and will not be changed. Use --out name.tf.", p.Destination.File)
	}
	return p.module.Plan(p.Destination.File, p.Content)
}

// Print shows the proposal. With writing, it says that the file is about to be created.
func (p *Proposal) Print(w io.Writer, writing bool) {
	if p.Existing != nil {
		fmt.Fprintf(w, "%s is already declared at %s with the same content. No change needed.\n", p.Address, p.Existing)
		return
	}
	switch {
	case p.Destination.Occupied:
		hint := "use --out name.tf"
		if p.Alternative != "" {
			hint = "use --out " + p.Alternative
		}
		fmt.Fprintf(w, "%s already exists and will not be changed. Add this snippet by hand or %s.\n\n", p.Destination.File, hint)
	case writing:
		fmt.Fprintf(w, "Content of %s (new file)\n\n", p.Destination.File)
	default:
		fmt.Fprintf(w, "Preview of %s (new file, not written)\n\n", p.Destination.File)
	}
	fmt.Fprintf(w, "%s\n", p.Content)
	for _, s := range p.Summary {
		fmt.Fprintln(w, s)
	}
	if p.MissingProvider != "" {
		fmt.Fprintf(w, "\nNote: this directory has no provider %q block. Check where its configuration comes from.\n", p.MissingProvider)
	}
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
