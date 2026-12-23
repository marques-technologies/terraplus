package schema

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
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
	bin, err := exec.LookPath("terraform")
	if err != nil {
		return nil, exit.Failuref("terraform not found in PATH. Install it from https://developer.hashicorp.com/terraform/install")
	}
	if bin, err = filepath.Abs(bin); err != nil {
		return nil, err
	}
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

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "providers", "schema", "-json")
	cmd.Dir = tmp
	cmd.Env = environ()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, exit.Failuref("canceled")
		}
		return nil, exit.Failuref("terraform providers schema failed (%v):\n%s\n%s",
			err, strings.TrimSpace(stderr.String()), initHint)
	}
	return stdout.Bytes(), nil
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

// environ drops what would change the output or point back at the module.
func environ() []string {
	env := []string{"TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1", "NO_COLOR=1"}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if key == "TF_DATA_DIR" || key == "TF_WORKSPACE" || strings.HasPrefix(key, "TF_CLI_ARGS") {
			continue
		}
		env = append(env, kv)
	}
	return env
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
