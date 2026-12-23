package schema

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/terraform"
	"github.com/zclconf/go-cty/cty"
)

// Runner produces the output of "terraform providers schema -json" for a module.
type Runner func(ctx context.Context, dir string, lock *Lock) ([]byte, error)

// Terraform runs the command in a temporary directory that holds only the provider
// list from the lock and a link to the plugins already installed.
//
// Inside the module, the same command would also load the backend and the state,
// which terraplus promises not to read. The resulting schema is the same.
func Terraform(ctx context.Context, dir string, lock *Lock) ([]byte, error) {
	plugins, err := pluginDir(dir)
	if err != nil {
		return nil, err
	}

	tmp, err := os.MkdirTemp("", "terraplus-")
	if err != nil {
		return nil, exit.Failuref("could not create the temporary directory: %v", err)
	}
	defer os.RemoveAll(tmp)
	if err := errors.Join(
		os.WriteFile(filepath.Join(tmp, lockFile), lock.raw, 0o600),
		os.WriteFile(filepath.Join(tmp, "main.tf"), requirements(lock), 0o600),
		os.Mkdir(filepath.Join(tmp, ".terraform"), 0o700),
		os.Symlink(plugins, filepath.Join(tmp, ".terraform", "providers")),
	); err != nil {
		return nil, exit.Failuref("could not prepare the query: %v", err)
	}

	out, err := terraform.Run(ctx, tmp, "providers", "schema", "-json")
	if err != nil {
		return nil, exit.Failuref("%v\n%s", err, initHint)
	}
	return out, nil
}

func pluginDir(dir string) (string, error) {
	data := os.Getenv("TF_DATA_DIR")
	if data == "" {
		data = ".terraform"
	}
	if !filepath.IsAbs(data) {
		data = filepath.Join(dir, data)
	}
	p, err := filepath.Abs(filepath.Join(data, "providers"))
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(p); err != nil || !info.IsDir() {
		return "", exit.Failuref("the locked providers are not installed in this module.\n%s", initHint)
	}
	return p, nil
}

func requirements(lock *Lock) []byte {
	f := hclwrite.NewEmptyFile()
	b := f.Body().AppendNewBlock("terraform", nil).Body().AppendNewBlock("required_providers", nil).Body()
	for i, p := range lock.Providers {
		b.SetAttributeValue(fmt.Sprintf("p%d", i), cty.ObjectVal(map[string]cty.Value{
			"source":  cty.StringVal(p.Source),
			"version": cty.StringVal(p.Version),
		}))
	}
	return f.Bytes()
}
