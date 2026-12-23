// Package schema queries the schema of the providers selected in the module.
package schema

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terra-plus/terraplus/internal/exit"
)

// Kind separates what Terraform manages from what it only reads.
type Kind int

const (
	Managed Kind = iota
	Data
)

func (k Kind) String() string {
	if k == Data {
		return "data source"
	}
	return "resource"
}

// Entry is a type available in the module.
type Entry struct {
	Type            string
	Kind            Kind
	Source, Version string // provider and version from the lock
	Block           *tfjson.SchemaBlock
}

// Index holds the types of every provider in the module.
type Index struct {
	entries   []Entry
	providers map[string]*tfjson.SchemaBlock
}

// Load reads the lock in dir and gets the schema through run.
func Load(ctx context.Context, dir string, run Runner) (*Index, error) {
	lock, err := ReadLock(dir)
	if err != nil {
		return nil, err
	}
	return load(ctx, dir, lock, run)
}

func load(ctx context.Context, dir string, lock *Lock, run Runner) (*Index, error) {
	raw, err := run(ctx, dir, lock)
	if err != nil {
		return nil, err
	}
	return parse(raw, lock)
}

func parse(raw []byte, lock *Lock) (*Index, error) {
	var doc tfjson.ProviderSchemas
	if err := json.Unmarshal(raw, &doc); err != nil { // also validates format_version
		return nil, exit.Failuref("unrecognized schema format: %v", err)
	}
	ix := &Index{providers: map[string]*tfjson.SchemaBlock{}}
	for _, p := range lock.Providers {
		s, ok := doc.Schemas[p.Source]
		if !ok || s == nil {
			return nil, exit.Failuref("the schema returned by Terraform does not contain %s.\n%s", p.Source, initHint)
		}
		if s.ConfigSchema != nil && s.ConfigSchema.Block != nil {
			ix.providers[p.Source] = s.ConfigSchema.Block
		}
		add := func(kind Kind, types map[string]*tfjson.Schema) {
			for name, t := range types {
				if t != nil && t.Block != nil {
					ix.entries = append(ix.entries, Entry{name, kind, p.Source, p.Version, t.Block})
				}
			}
		}
		add(Managed, s.ResourceSchemas)
		add(Data, s.DataSourceSchemas)
	}
	return ix, nil
}

// Search finds a fragment of the type, ignoring case. Exact matches come first, then
// prefixes, then other matches; ties are sorted by name. The provider prefix is
// optional: "namespace" is an exact match for kubernetes_namespace.
func (ix *Index) Search(term string) []Entry {
	term = strings.ToLower(strings.TrimSpace(term))
	type hit struct {
		Entry
		rank int
	}
	var hits []hit
	for _, e := range ix.entries {
		if r := rank(strings.ToLower(e.Type), term); r >= 0 {
			hits = append(hits, hit{e, r})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		switch {
		case a.rank != b.rank:
			return a.rank < b.rank
		case a.Type != b.Type:
			return a.Type < b.Type
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		}
		return a.Source < b.Source
	})
	out := make([]Entry, len(hits))
	for i, h := range hits {
		out[i] = h.Entry
	}
	return out
}

func rank(typ, term string) int {
	_, short, _ := strings.Cut(typ, "_")
	switch {
	case term == "":
		return -1
	case typ == term || short == term:
		return 0
	case strings.HasPrefix(typ, term) || strings.HasPrefix(short, term):
		return 1
	case strings.Contains(typ, term):
		return 2
	}
	return -1
}

// Find returns the types with the exact name and kind. There can be more than one when
// two providers offer the same name.
func (ix *Index) Find(typ string, kind Kind) []Entry {
	var out []Entry
	for _, e := range ix.entries {
		if e.Type == typ && e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// Provider returns the configuration schema of a provider. It is never nil.
func (ix *Index) Provider(source string) *tfjson.SchemaBlock {
	if b := ix.providers[source]; b != nil {
		return b
	}
	return &tfjson.SchemaBlock{}
}

// Resources returns every managed resource, sorted by type.
func (ix *Index) Resources() []Entry { return ix.Types(Managed) }

// Types returns every type of one kind, sorted by name.
func (ix *Index) Types(kind Kind) []Entry {
	var out []Entry
	for _, e := range ix.entries {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Source < out[j].Source
	})
	return out
}
