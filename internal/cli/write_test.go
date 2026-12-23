package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/testutil"
)

var addWrite = append(append([]string(nil), add...), "--write")

var configMap = []string{"add", "kubernetes_config_map_v1", "--label", "config", "--name", "app-config"}

const configMapBlock = `resource "kubernetes_config_map_v1" "config" {
  metadata {
    name      = "app-config"
    namespace = kubernetes_namespace_v1.app.metadata[0].name
  }

  data = {
    LOG_LEVEL = "info"
  }
}
`

// changes compares two snapshots: files added, and whether earlier ones survived.
func changes(t *testing.T, dir string, before, after testutil.Files) map[string]string {
	t.Helper()
	added := map[string]string{}
	for path, content := range after {
		old, existed := before[path]
		switch {
		case !existed:
			rel, _ := filepath.Rel(dir, path)
			added[rel] = content
		case old != content:
			t.Errorf("%s changed", path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("%s was deleted", path)
		}
	}
	return added
}

func TestAddWrite(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"notes.tf": "# mine,   not formatted\nlocals {  a=1 }\n"})
	before := testutil.Snapshot(t, dir)
	execute(dir, nil, testutil.Runner, addWrite...).expect(t, exit.OK, "Created main.tf")
	execute(dir, nil, testutil.Runner, append(configMap, "--namespace-ref", "app", "--entry", "LOG_LEVEL=info", "--write")...).
		expect(t, exit.OK, "Created configmaps.tf", "creates it first")

	added := changes(t, dir, before, testutil.Snapshot(t, dir))
	if len(added) != 2 || added["main.tf"] != block || added["configmaps.tf"] != configMapBlock {
		t.Errorf("added = %v", added)
	}
	run(t, dir, nil, addWrite...).expect(t, exit.OK, "No change needed")
}

func TestWriteRefusesOccupiedDestination(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"main.tf": "# a\n", "namespaces.tf": "# b\n"})
	r := run(t, dir, nil, addWrite...)
	if r.code != exit.Conflict || !strings.Contains(r.out, block) || !strings.Contains(r.stderr, "Nothing was written") {
		t.Errorf("result = %+v", r)
	}
}

// Another process changes the module while terraplus reads the schema.
func TestWriteCancelsWhenModuleChanges(t *testing.T) {
	for name, content := range map[string]string{
		"main.tf":             "# someone else\n",
		"other.tf":            block,
		"terraform.tf":        testutil.Terraform + "# edited\n",
		".terraform.lock.hcl": testutil.Lock("3.5.0"),
	} {
		t.Run(name, func(t *testing.T) {
			dir := testutil.Module(t, nil)
			runner := func(ctx context.Context, d string, l *schema.Lock) ([]byte, error) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Error(err)
				}
				return testutil.Runner(ctx, d, l)
			}
			r := execute(dir, nil, runner, addWrite...)
			if r.code != exit.Conflict || !strings.Contains(r.stderr, "module changed") {
				t.Errorf("result = %+v", r)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != content {
				t.Errorf("%s was overwritten", name)
			}
			if _, err := os.Lstat(filepath.Join(dir, "main.tf")); name != "main.tf" && err == nil {
				t.Error("main.tf was created")
			}
		})
	}
}

func TestWriteRefusesSymlinks(t *testing.T) {
	dir := testutil.Module(t, nil)
	link := filepath.Join(testutil.Dir(t), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	r := execute(link, nil, testutil.Runner, addWrite...)
	if r.code != exit.Usage || !strings.Contains(r.stderr, dir) {
		t.Errorf("add through a link = %+v", r)
	}
	run(t, dir, nil, "new", filepath.Join(link, "infra"), "--version", "3.6.0", "--context", "c", "--write").
		expect(t, exit.Usage, "symbolic link")
}

func TestConfigMapPreview(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"main.tf": block})
	run(t, dir, nil, append(configMap, "--namespace-ref", "app", "--entry", "LOG_LEVEL=info")...).
		expect(t, exit.OK, "Preview of configmaps.tf", configMapBlock, "Do not put passwords")
	run(t, dir, nil, configMap...).expect(t, exit.OK, `uses the "default" namespace`)
	run(t, dir, nil, "explain", "kubernetes_config_map_v1").expect(t, exit.OK, "TERRAPLUS NOTES")
}

func TestConfigMapRefusals(t *testing.T) {
	multi := strings.Replace(block, "  metadata", "  count = 2\n  metadata", 1)
	dir := testutil.Module(t, testutil.Files{"main.tf": block, "multi.tf": strings.Replace(multi, `"app"`, `"many"`, 1)})
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--namespace-ref", "nope"}, "can be used: app"},
		{[]string{"--namespace-ref", "many"}, "does not guess"},
		{[]string{"--namespace-ref", ""}, "invalid label"},
		{[]string{"--entry", "novalue"}, "KEY=VALUE"},
		{[]string{"--entry", "bad key=1"}, "invalid entry key"},
		{[]string{"--entry", "A=1", "--entry", "A=2"}, "more than once"},
		{[]string{"--name", "a..b"}, "invalid ConfigMap name"},
	} {
		run(t, dir, nil, append(configMap, tt.args...)...).expect(t, exit.Usage, tt.want)
	}
}

func TestConfigMapInteractive(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"main.tf": block})
	answers := "config\napp-config\nnope\napp\nLOG_LEVEL=info\nLOG_LEVEL=x\n\n"
	run(t, dir, &answers, "add", "kubernetes_config_map_v1").expect(t, exit.OK, "not in the list", "already given", configMapBlock)

	// Complete arguments never ask, even in a terminal.
	none := ""
	run(t, dir, &none, configMap...).expect(t, exit.OK)
}

func TestNew(t *testing.T) {
	parent := testutil.Dir(t)
	args := []string{"new", "infra", "--version", "3.6.0", "--context", "kind-dev"}
	run(t, parent, nil, args...).expect(t, exit.OK, "Nothing was written", testutil.Terraform, testutil.Provider, "*.tfstate")
	if _, err := os.Stat(filepath.Join(parent, "infra")); err == nil {
		t.Fatal("the preview created the directory")
	}

	execute(parent, nil, testutil.Runner, append(args, "--write")...).expect(t, exit.OK, "Created 3 files", "terraform init")
	files := testutil.Snapshot(t, filepath.Join(parent, "infra"))
	if len(files) != 3 || files[filepath.Join(parent, "infra", "terraform.tf")] != testutil.Terraform {
		t.Errorf("files = %v", files)
	}
	if strings.Contains(files[filepath.Join(parent, "infra", ".gitignore")], "\n.terraform.lock.hcl") {
		t.Error("the lock file must not be ignored")
	}
	run(t, parent, nil, append(args, "--write")...).expect(t, exit.Conflict, "not empty")
}

func TestNewRefusals(t *testing.T) {
	parent := testutil.Dir(t)
	run(t, parent, nil, "new", "x").expect(t, exit.Usage, "--version, --context")
	run(t, parent, nil, "new", "x", "--version", "~> 3.0", "--context", "c").expect(t, exit.Usage, "exact one")
	run(t, parent, nil, "new", "x", "--version", "3.6.0", "--context", "").expect(t, exit.Usage, "invalid context")
	run(t, parent, nil, "new", "x", "--version", "3.6.0", "--context", "c", "--provider", "hashicorp/aws").expect(t, exit.Usage, "not supported")
	run(t, parent, nil, "new", "a/b", "--version", "3.6.0", "--context", "c").expect(t, exit.OK)
	r := execute(parent, nil, testutil.Runner, "new", "a/b", "--version", "3.6.0", "--context", "c", "--write")
	if r.code != exit.Failure {
		t.Errorf("missing parent = %+v", r)
	}
	run(t, parent, nil, "new", "y", "--version", "3.5.0", "--context", "c").expect(t, exit.OK, "only generates for version 3.6.0")
}
