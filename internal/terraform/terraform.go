// Package terraform runs the user's Terraform. Only init, validate and providers
// schema are used, always in directories that terraplus created.
package terraform

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/marques-technologies/terraplus/internal/exit"
)

// Find returns the path of the terraform executable.
func Find() (string, error) {
	bin, err := exec.LookPath("terraform")
	if err != nil {
		return "", exit.Failuref("terraform not found in PATH. Install it from https://developer.hashicorp.com/terraform/install")
	}
	return filepath.Abs(bin)
}

// Run executes a Terraform command in dir and returns its standard output.
func Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	bin, err := Find()
	if err != nil {
		return nil, err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = environ()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, exit.Failuref("canceled")
		}
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return nil, exit.Failuref("could not run terraform: %v", err)
		}
		return nil, exit.Failuref("terraform %s failed:\n%s", args[0], strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// Init installs the providers of the configuration in dir.
func Init(ctx context.Context, dir string) error {
	_, err := Run(ctx, dir, "init", "-backend=false", "-input=false", "-no-color")
	return err
}

// Validate checks the configuration in dir. It contacts no provider API.
func Validate(ctx context.Context, dir string) error {
	_, err := Run(ctx, dir, "validate", "-no-color")
	return err
}

// environ drops what would change the output or point at another module.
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
