// Package scaffold prepares the first files of a new module.
package scaffold

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/write"
	"github.com/zclconf/go-cty/cty"
)

// KubernetesProvider is the only provider that new supports.
const KubernetesProvider = "hashicorp/kubernetes"

// Options are the choices for a new module.
type Options struct {
	Provider, Version, Kubeconfig, Context string
}

var exactVersion = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$`)

// CheckVersion accepts only an exact version, not a constraint.
func CheckVersion(s string) error {
	if !exactVersion.MatchString(s) {
		return exit.Usagef("invalid version %q: give an exact one, such as 3.6.0", s)
	}
	return nil
}

// CheckContext validates a kubeconfig context name.
func CheckContext(s string) error { return checkText("context", s) }

func checkText(what, s string) error {
	if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return exit.Usagef("invalid %s %q: it cannot be empty or contain control characters", what, s)
	}
	return nil
}

func (o Options) Validate() error {
	if o.Provider != KubernetesProvider {
		return exit.Usagef("provider %q is not supported. Available: %s", o.Provider, KubernetesProvider)
	}
	return errors.Join(CheckVersion(o.Version), checkText("kubeconfig path", o.Kubeconfig), CheckContext(o.Context))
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

// Files returns the files of the new module.
func (o Options) Files() []write.File {
	tf := hclwrite.NewEmptyFile()
	tf.Body().AppendNewBlock("terraform", nil).Body().
		AppendNewBlock("required_providers", nil).Body().
		SetAttributeValue("kubernetes", cty.ObjectVal(map[string]cty.Value{
			"source":  cty.StringVal(o.Provider),
			"version": cty.StringVal(o.Version),
		}))

	providers := hclwrite.NewEmptyFile()
	p := providers.Body().AppendNewBlock("provider", []string{"kubernetes"}).Body()
	p.SetAttributeValue("config_path", cty.StringVal(o.Kubeconfig))
	p.SetAttributeValue("config_context", cty.StringVal(o.Context))

	return []write.File{
		{Name: "terraform.tf", Content: hclwrite.Format(tf.Bytes())},
		{Name: "providers.tf", Content: hclwrite.Format(providers.Bytes())},
		{Name: ".gitignore", Content: []byte(gitignore)},
	}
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
func (o Options) Write(dir string) error {
	if err := CheckDestination(dir); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return exit.Failuref("could not create %s: %v", dir, err)
	}
	return write.Create(dir, o.Files())
}
