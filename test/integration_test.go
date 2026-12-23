//go:build integration

// Package test runs the built CLI against a real Terraform and provider. It
// never contacts a cluster: there is no plan or apply.
package test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marques-technologies/terraplus/internal/testutil"
)

func command(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CHECKPOINT_DISABLE=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func must(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	out, err := command(t, dir, name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

func TestModuleFlow(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "terraplus")
	must(t, "..", "go", "build", "-o", bin, "./cmd/terraplus")

	parent := testutil.Dir(t)
	must(t, parent, bin, "new", "infra", "--version", "3.6.0", "--context", "kind-dev", "--write")
	dir := filepath.Join(parent, "infra")
	must(t, dir, "terraform", "init", "-backend=false", "-input=false")

	// An unreadable state proves that terraplus does not load it.
	state := filepath.Join(dir, "terraform.tfstate")
	if err := os.WriteFile(state, []byte("not a state"), 0o600); err != nil {
		t.Fatal(err)
	}
	namespace := []string{"add", "kubernetes_namespace_v1", "--label", "app", "--name", "custor-dev"}
	before := testutil.Snapshot(t, dir)
	if out := must(t, dir, bin, "search", "namespace"); !strings.Contains(out, "kubernetes_namespace_v1") {
		t.Errorf("search:\n%s", out)
	}
	must(t, dir, bin, "explain", "kubernetes_deployment_v1", "spec.template")
	must(t, dir, bin, namespace...)
	if !maps.Equal(before, testutil.Snapshot(t, dir)) {
		t.Error("a lookup or preview changed the module")
	}

	must(t, dir, bin, append(namespace, "--write")...)
	must(t, dir, bin, "add", "kubernetes_config_map_v1", "--label", "config", "--name", "app-config",
		"--namespace-ref", "app", "--entry", "LOG_LEVEL=info", "--entry", "app.conf=say \"${hi}\"\nfor", "--entry", "for=x", "--write")
	after := testutil.Snapshot(t, dir)
	for path, content := range before {
		if after[path] != content {
			t.Errorf("%s changed", path)
		}
	}
	if len(after) != len(before)+2 {
		t.Errorf("%d files before, %d after", len(before), len(after))
	}

	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	must(t, dir, "terraform", "fmt", "-check")
	must(t, dir, "terraform", "validate")
	if again := must(t, dir, bin, append(namespace, "--write")...); !strings.Contains(again, "No change needed") {
		t.Errorf("second run:\n%s", again)
	}
}
