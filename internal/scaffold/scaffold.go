// Package scaffold prepares the first files of a new module.
package scaffold

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/marques-technologies/terraplus/internal/build"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/registry"
	"github.com/marques-technologies/terraplus/internal/write"
	"github.com/zclconf/go-cty/cty"
)

// Kubernetes is the source of the Kubernetes provider.
const Kubernetes = "hashicorp/kubernetes"

// Provider is a provider of the new module.
type Provider struct {
	Source, Version string
	Settings        []build.Setting
	// Schema of the configuration. When nil, the settings are written as text.
	Schema *tfjson.SchemaBlock
}

// Name is the local name of the provider in the module.
func (p Provider) Name() string {
	_, name, _ := strings.Cut(p.Source, "/")
	return strings.ToLower(name)
}

// ParseProvider reads SOURCE or SOURCE@VERSION.
func ParseProvider(s string) (Provider, error) {
	source, version, found := strings.Cut(s, "@")
	if err := registry.CheckSource(source); err != nil {
		return Provider{}, err
	}
	if found {
		if err := CheckVersion(version); err != nil {
			return Provider{}, err
		}
	}
	return Provider{Source: source, Version: version}, nil
}

var exactVersion = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$`)

// CheckVersion accepts only an exact version, not a constraint.
func CheckVersion(s string) error {
	if !exactVersion.MatchString(s) {
		return exit.Usagef("invalid version %q: give an exact one, such as 3.6.0", s)
	}
	return nil
}

// CheckProviders refuses providers that would have the same name in the module.
func CheckProviders(sources []string) error {
	seen := map[string]string{}
	for _, s := range sources {
		name := Provider{Source: s}.Name()
		if other, ok := seen[name]; ok {
			return exit.Usagef("%s and %s would both be called %q in the module. Choose one of them", other, s, name)
		}
		seen[name] = s
	}
	return nil
}

const gitignore = `# Local Terraform cache
.terraform/

# State and plans can hold sensitive data
*.tfstate
*.tfstate.*
*.tfplan

# Local values
*.tfvars
*.tfvars.json

# Keep .terraform.lock.hcl in Git: it records the provider versions
`

// Requirements returns terraform.tf.
func Requirements(providers []Provider) write.File {
	f := hclwrite.NewEmptyFile()
	b := f.Body().AppendNewBlock("terraform", nil).Body().AppendNewBlock("required_providers", nil).Body()
	for _, p := range sorted(providers) {
		b.SetAttributeValue(p.Name(), cty.ObjectVal(map[string]cty.Value{
			"source":  cty.StringVal(p.Source),
			"version": cty.StringVal(p.Version),
		}))
	}
	return write.File{Name: "terraform.tf", Content: hclwrite.Format(f.Bytes())}
}

// Files returns the first files of the module.
func Files(providers []Provider) ([]write.File, error) {
	f := hclwrite.NewEmptyFile()
	for i, p := range sorted(providers) {
		if i > 0 {
			f.Body().AppendNewline()
		}
		b := f.Body().AppendNewBlock("provider", []string{p.Name()}).Body()
		if p.Schema != nil {
			if err := build.Write(b, p.Schema, p.Settings); err != nil {
				return nil, err
			}
			continue
		}
		for _, s := range p.Settings {
			b.SetAttributeValue(s.Path, cty.StringVal(s.Value))
		}
	}
	return []write.File{
		Requirements(providers),
		{Name: "providers.tf", Content: hclwrite.Format(f.Bytes())},
		{Name: ".gitignore", Content: []byte(gitignore)},
	}, nil
}

func sorted(providers []Provider) []Provider {
	return slices.SortedFunc(slices.Values(providers), func(a, b Provider) int { return cmp.Compare(a.Name(), b.Name()) })
}

// CheckDestination accepts a directory that does not exist yet or is empty.
func CheckDestination(dir string) error {
	if err := write.CheckPath(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return exit.Conflictf("%s cannot be used as a new module: %v", dir, err)
	case len(entries) > 0:
		return exit.Conflictf("%s is not empty. Nothing was changed. Choose a new or empty directory.", dir)
	}
	return nil
}

// Write creates the module, checking the destination again.
func Write(dir string, files []write.File) error {
	if err := CheckDestination(dir); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return exit.Failuref("could not create %s: %v", dir, err)
	}
	return write.Create(dir, files)
}
