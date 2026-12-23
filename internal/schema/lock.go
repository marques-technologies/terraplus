package schema

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/zclconf/go-cty/cty"
)

const lockFile = ".terraform.lock.hcl"

const initHint = "Run terraform init in this directory and try again. terraplus does not install or update dependencies."

// Locked is a provider selected in .terraform.lock.hcl.
type Locked struct {
	Source, Version string
}

// Lock is a module's provider selection.
type Lock struct {
	Providers []Locked
	raw       []byte
}

// ReadLock reads the version selection of the module in dir.
func ReadLock(dir string) (*Lock, error) {
	src, err := os.ReadFile(filepath.Join(dir, lockFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, exit.Failuref("%s not found: the module is not initialized.\n%s", lockFile, initHint)
	}
	if err != nil {
		return nil, exit.Failuref("could not read %s: %v", lockFile, err)
	}
	f, diags := hclsyntax.ParseConfig(src, lockFile, hcl.InitialPos)
	if diags.HasErrors() {
		return nil, exit.Failuref("invalid %s: %s", lockFile, diags.Error())
	}
	l := &Lock{raw: src}
	for _, b := range f.Body.(*hclsyntax.Body).Blocks {
		if b.Type != "provider" || len(b.Labels) != 1 {
			continue
		}
		attr, ok := b.Body.Attributes["version"]
		if !ok {
			return nil, exit.Failuref("%s: provider %s has no version", lockFile, b.Labels[0])
		}
		v, diags := attr.Expr.Value(nil)
		if diags.HasErrors() || v.IsNull() || v.Type() != cty.String {
			return nil, exit.Failuref("%s: invalid version for %s", lockFile, b.Labels[0])
		}
		l.Providers = append(l.Providers, Locked{b.Labels[0], v.AsString()})
	}
	if len(l.Providers) == 0 {
		return nil, exit.Failuref("%s does not select any provider.\n%s", lockFile, initHint)
	}
	sort.Slice(l.Providers, func(i, j int) bool { return l.Providers[i].Source < l.Providers[j].Source })
	return l, nil
}
