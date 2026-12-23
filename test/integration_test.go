//go:build integration

// Package test runs the built CLI against a real Terraform and provider. It
// never contacts a cluster: there is no plan or apply.
package test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/terra-plus/terraplus/internal/testutil"
)

func command(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CHECKPOINT_DISABLE=1")
	if filepath.Base(name) == "terraplus" {
		cmd.Env = append(cmd.Env, "XDG_CACHE_HOME="+cacheHome(name))
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// cacheHome keeps the cache of a test apart from the user's, next to the binary.
func cacheHome(bin string) string { return filepath.Join(filepath.Dir(bin), "cache") }

func must(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	out, err := command(t, dir, name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

func binary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "terraplus")
	must(t, "..", "go", "build", "-o", bin, "./cmd/terraplus")
	return bin
}

// checkMCP uses the MCP server, started as a client would.
func checkMCP(t *testing.T, dir, bin string) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	server := exec.Command(bin, "mcp", "--chdir", dir)
	server.Env = append(os.Environ(), "XDG_CACHE_HOME="+cacheHome(bin))
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "explain", Arguments: map[string]any{"type": "kubernetes_namespace_v1"}})
	if err != nil || r.IsError || !strings.Contains(r.Content[0].(*mcp.TextContent).Text, "hashicorp/kubernetes 3.6.0") {
		t.Errorf("explain: %v, %+v", err, r)
	}
	r, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "preview_add", Arguments: map[string]any{
		"type": "kubernetes_namespace_v1", "label": "app", "set": []string{"metadata.name=custor-dev"}}})
	if err != nil || r.IsError || !strings.Contains(r.Content[0].(*mcp.TextContent).Text, "Preview of main.tf") {
		t.Errorf("preview_add: %v, %+v", err, r)
	}
	r, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "preview_add", Arguments: map[string]any{
		"type": "kubernetes_config_map_v1", "label": "config", "set": []string{"metadata.name=config"},
		"expr":   []string{"metadata.namespace=kubernetes_namespace_v1.app.id"},
		"before": []map[string]any{{"type": "kubernetes_namespace_v1", "label": "app", "set": []string{"metadata.name=custor-dev"}}}}})
	if err != nil || r.IsError || strings.Count(r.Content[0].(*mcp.TextContent).Text, "Preview of ") != 2 {
		t.Errorf("preview_add with before: %v, %+v", err, r)
	}
	if err := session.Close(); err != nil {
		t.Errorf("the server did not stop cleanly: %v", err)
	}
}

// Resources without a recipe, straight from the schema: blocks, nested objects, types
// and references between providers.
func TestAnyProvider(t *testing.T) {
	t.Parallel()
	bin, parent := binary(t), testutil.Dir(t)
	must(t, parent, bin, "new", "infra", "--provider", "hashicorp/helm@3.3.0", "--provider", "hashicorp/random@3.9.1", "--write")
	dir := filepath.Join(parent, "infra")
	must(t, dir, "terraform", "init", "-backend=false", "-input=false")
	must(t, dir, bin, "add", "random_password", "--label", "db", "--set", "length=20", "--set", "keepers.a=1", "--write")
	must(t, dir, bin, "add", "helm_release", "--label", "web", "--set", "name=web", "--set", "chart=nginx", "--set", "timeout=60",
		"--set", "set[0].name=a", "--set", "set[0].value=b", "--expr", "description=random_password.db.id", "--set", "postrender.binary_path=x", "--write")
	must(t, dir, bin, "add", "random_password", "--label", "many", "--count", "2", "--set", "length=20", "--expr", "keepers.index=count.index", "--write")
	must(t, dir, bin, "add", "random_password", "--label", "each", "--for-each", `toset(["a", "b"])`, "--set", "length=20", "--expr", "keepers.name=each.key", "--out", "each.tf", "--write")
	must(t, dir, "terraform", "fmt", "-check")
	must(t, dir, "terraform", "validate")
}

func TestKubernetesFlow(t *testing.T) {
	t.Parallel()
	bin := binary(t)

	parent := testutil.Dir(t)
	must(t, parent, bin, "new", "infra",
		"--provider", "hashicorp/kubernetes@3.6.0", "--context", "kind-dev", "--write")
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
	if runtime.GOOS == "linux" { // macOS has no variable for the cache directory
		cached, _ := filepath.Glob(filepath.Join(cacheHome(bin), "terraplus", "schemas", "*.json.gz"))
		if len(cached) != 1 {
			t.Errorf("cached schemas = %v", cached)
		}
	}
	checkMCP(t, dir, bin)
	must(t, dir, bin, namespace...)
	if !maps.Equal(before, testutil.Snapshot(t, dir)) {
		t.Error("a lookup or preview changed the module")
	}

	must(t, dir, bin, append(namespace, "--write")...)
	must(t, dir, bin, "add", "kubernetes_config_map_v1", "--label", "config", "--name", "app-config",
		"--namespace-ref", "app", "--entry", "LOG_LEVEL=info", "--entry", "app.conf=say \"${hi}\"\nfor", "--entry", "for=x", "--write")
	must(t, dir, bin, "add", "kubernetes_deployment_v1", "--label", "api", "--name", "custor-api", "--image", "custor/api:1.0.0",
		"--replicas", "3", "--container-port", "8080", "--namespace-ref", "app", "--config-ref", "config", "--write")
	must(t, dir, bin, "add", "kubernetes_service_v1", "--label", "api", "--name", "custor-api", "--deployment-ref", "api",
		"--target-port", "8080", "--write")
	after := testutil.Snapshot(t, dir)
	for path, content := range before {
		if after[path] != content {
			t.Errorf("%s changed", path)
		}
	}
	if len(after) != len(before)+4 {
		t.Errorf("%d files before, %d after", len(before), len(after))
	}

	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	must(t, dir, "terraform", "fmt", "-check")
	must(t, dir, "terraform", "validate")
	must(t, dir, bin, "add", "--data", "kubernetes_namespace_v1", "--label", "system", "--set", "metadata.name=kube-system", "--write")
	must(t, dir, "terraform", "fmt", "-check")
	must(t, dir, "terraform", "validate")
	if again := must(t, dir, bin, append(namespace, "--write")...); !strings.Contains(again, "No change needed") {
		t.Errorf("second run:\n%s", again)
	}
}
