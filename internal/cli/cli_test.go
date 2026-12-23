package cli

import (
	"bufio"
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/testutil"
)

type result struct {
	code        int
	out, stderr string
}

// run executes a command that must not write, and fails the test if any module file changed.
func run(t *testing.T, dir string, answers *string, args ...string) result {
	t.Helper()
	before := testutil.Snapshot(t, dir)
	r := execute(dir, answers, testutil.Runner, args...)
	if !maps.Equal(before, testutil.Snapshot(t, dir)) {
		t.Error("the command changed the module")
	}
	return r
}

func execute(dir string, answers *string, runner schema.Runner, args ...string) result {
	var out, stderr bytes.Buffer
	a := &app{in: bufio.NewReader(strings.NewReader("")), out: &out, err: &stderr, run: runner}
	if answers != nil {
		a.in, a.interactive = bufio.NewReader(strings.NewReader(*answers)), true
	}
	code := a.execute(context.Background(), append([]string{"--chdir", dir}, args...))
	return result{code, out.String(), stderr.String()}
}

func (r result) expect(t *testing.T, code int, want ...string) {
	t.Helper()
	if r.code != code {
		t.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", r.code, code, r.out, r.stderr)
	}
	for _, w := range want {
		if text := r.out + r.stderr; !strings.Contains(text, w) {
			t.Errorf("output does not contain %q:\n%s", w, text)
		}
	}
	if code != exit.OK && (r.out != "" || r.stderr == "") {
		t.Errorf("errors must go to stderr only\nstdout: %s\nstderr: %s", r.out, r.stderr)
	}
}

const block = `resource "kubernetes_namespace_v1" "app" {
  metadata {
    name = "custor-dev"
  }
}
`

var add = []string{"add", "kubernetes_namespace_v1", "--label", "app", "--name", "custor-dev"}

func TestSearchOrdersMatches(t *testing.T) {
	r := run(t, testutil.Module(t, nil), nil, "search", "NameSpace")
	r.expect(t, exit.OK)
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(r.out), "\n")[1:] {
		f := strings.Fields(line)
		got = append(got, f[0]+" "+f[1])
	}
	want := "kubernetes_namespace resource,kubernetes_namespace data,kubernetes_namespace_v1 resource,kubernetes_namespace_v1 data,kubernetes_all_namespaces data"
	if strings.Join(got, ",") != want {
		t.Errorf("order = %v", got)
	}
}

func TestSearchWithoutMatches(t *testing.T) {
	run(t, testutil.Module(t, nil), nil, "search", "bucket").expect(t, exit.OK, "No type contains")
}

func TestExplain(t *testing.T) {
	dir := testutil.Module(t, nil)
	run(t, dir, nil, "explain", "kubernetes_namespace_v1").expect(t, exit.OK,
		"hashicorp/kubernetes 3.6.0", "TERRAPLUS NOTES", "PROVIDER SCHEMA",
		"annotations: map(string)", "name: string [computed if omitted]",
		"Computed only (not configurable)", noDescription, "explain --data")
	run(t, dir, nil, "explain", "--data", "kubernetes_namespace_v1").expect(t, exit.OK, "data source ·")
	run(t, dir, nil, "explain", "kubernetes_all_namespaces").expect(t, exit.OK, "data source ·")
	run(t, dir, nil, "explain", "kubernetes_config_map_v1").expect(t, exit.OK, "metadata { } block, exactly 1")
	run(t, dir, nil, "explain", "kubernetes_ingress_v1", "spec.rule").expect(t, exit.OK, "spec.rule", "http { } block")
	run(t, dir, nil, "explain", "kubernetes_namespace_v1", "nope").expect(t, exit.Usage, "metadata, timeouts")
	run(t, dir, nil, "explain", "aws_vpc").expect(t, exit.Usage, "does not exist")
}

func TestAddPreview(t *testing.T) {
	tests := []struct {
		name  string
		files testutil.Files
		extra []string
		want  []string
	}{
		{"first resource goes to main.tf", nil, nil, []string{"Preview of main.tf", block}},
		{"main.tf is taken", testutil.Files{"main.tf": "# notes\n"}, nil, []string{"Preview of namespaces.tf", block}},
		{"module has resources", testutil.Files{"x.tf": `resource "terraform_data" "x" {}`}, nil, []string{"Preview of namespaces.tf"}},
		{"module has calls", testutil.Files{"x.tf": `module "x" { source = "./x" }`}, nil, []string{"Preview of namespaces.tf"}},
		{"data sources do not count", testutil.Files{"x.tf": `data "kubernetes_all_namespaces" "x" {}`}, nil, []string{"Preview of main.tf"}},
		{"thematic file is taken", testutil.Files{"main.tf": "# a\n", "namespaces.tf": "# b\n"}, nil, []string{"namespaces.tf already exists", block}},
		{"explicit file", nil, []string{"--out", "team.tf"}, []string{"Preview of team.tf"}},
		{"requirement in versions.tf", testutil.Files{"terraform.tf": "", "versions.tf": testutil.Terraform}, nil, []string{"Preview of main.tf"}},
		{"no provider block", testutil.Files{"providers.tf": ""}, nil, []string{"has no provider \"kubernetes\" block"}},
		{"equivalent block", testutil.Files{"network.tf": "# mine\nresource \"kubernetes_namespace_v1\" \"app\" {\nmetadata {\nname=\"custor-dev\"\n}\n}\n"}, nil, []string{"already declared at network.tf:2", "No change needed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run(t, testutil.Module(t, tt.files), nil, append(add, tt.extra...)...).expect(t, exit.OK, tt.want...)
		})
	}
}

func TestAddRefusals(t *testing.T) {
	other := strings.Replace(block, "custor-dev", "other", 1)
	tests := []struct {
		name  string
		files testutil.Files
		extra []string
		code  int
		want  string
	}{
		{"address with other content", testutil.Files{"network.tf": other}, nil, exit.Conflict, "network.tf:1"},
		{"--out does not solve a conflict", testutil.Files{"network.tf": other}, []string{"--out", "new.tf"}, exit.Conflict, "network.tf:1"},
		{"comment inside the block", testutil.Files{"a.tf": strings.Replace(block, "  metadata", "  # why\n  metadata", 1)}, nil, exit.Conflict, "a.tf:1"},
		{"--out is taken", testutil.Files{"team.tf": "# x\n"}, []string{"--out", "team.tf"}, exit.Conflict, "team.tf already exists"},
		{"--out with directory", nil, []string{"--out", "../x.tf"}, exit.Usage, "without directories"},
		{"--out hidden", nil, []string{"--out", ".x.tf"}, exit.Usage, "hidden"},
		{"--out override", nil, []string{"--out", "x_override.tf"}, exit.Usage, "override"},
		{"--out with other extension", nil, []string{"--out", "x.txt"}, exit.Usage, ".tf"},
		{"bad label", nil, []string{"--label", "1app"}, exit.Usage, "invalid label"},
		{"bad name", nil, []string{"--name", "Custor_Dev"}, exit.Usage, "invalid namespace name"},
		{"interpolation in the name", nil, []string{"--name", "${var.x}"}, exit.Usage, "invalid namespace name"},
		{"empty name", nil, []string{"--name", ""}, exit.Usage, "invalid namespace name"},
		{"flag of another recipe", nil, []string{"--entry", "A=b"}, exit.Usage, "does not apply"},
		{"broken syntax", testutil.Files{"bad.tf": "resource {"}, nil, exit.Failure, "bad.tf:1"},
		{"JSON configuration", testutil.Files{"x.tf.json": "{}"}, nil, exit.Failure, "x.tf.json"},
		{"override file", testutil.Files{"override.tf": "# x\n"}, nil, exit.Failure, "override.tf"},
		{"aliased provider", testutil.Files{"b.tf": "provider \"kubernetes\" {\n  alias = \"b\"\n}\n"}, nil, exit.Failure, "aliased"},
		{"two default providers", testutil.Files{"b.tf": "provider \"kubernetes\" {}\n"}, nil, exit.Failure, "duplicate default"},
		{"no requirement", testutil.Files{"terraform.tf": ""}, nil, exit.Failure, "Suggestion"},
		{"other source", testutil.Files{"terraform.tf": strings.Replace(testutil.Terraform, "hashicorp/", "acme/", 1)}, nil, exit.Failure, "acme/kubernetes"},
		{"not initialized", testutil.Files{".terraform.lock.hcl": ""}, nil, exit.Failure, "terraform init"},
		{"untested version", testutil.Files{".terraform.lock.hcl": testutil.Lock("3.5.0")}, nil, exit.Failure, "module uses 3.5.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run(t, testutil.Module(t, tt.files), nil, append(add, tt.extra...)...).expect(t, tt.code, tt.want)
		})
	}
}

func TestBrokenSymlinkStopsPreview(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"x.tf": `resource "terraform_data" "x" {}`})
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(dir, "namespaces.tf")); err != nil {
		t.Skip(err)
	}
	run(t, dir, nil, add...).expect(t, exit.Failure, "namespaces.tf")
}

func TestMissingArguments(t *testing.T) {
	dir := testutil.Module(t, nil)
	run(t, dir, nil, "add", "kubernetes_namespace_v1").expect(t, exit.Usage, "--label, --name")
	run(t, dir, nil, "add", "kubernetes_secret_v1").expect(t, exit.Usage, "no recipe")
	run(t, dir, nil, "search").expect(t, exit.Usage, "FRAGMENT")
	run(t, dir, nil, "search", "x", "--nope").expect(t, exit.Usage, "unknown flag")
	run(t, dir, nil, "nope").expect(t, exit.Usage, "unknown command")
}

func TestInteractive(t *testing.T) {
	dir := testutil.Module(t, nil)
	answers := "1bad\napp\ncustor-dev\n"
	run(t, dir, &answers, "add", "kubernetes_namespace_v1").expect(t, exit.OK, "invalid label", block)

	canceled := "app\n"
	run(t, dir, &canceled, "add", "kubernetes_namespace_v1").expect(t, exit.Failure, "canceled")
}

func TestCleanDropsTerminalEscapes(t *testing.T) {
	if got := describe("a\x1b[31m\n  b"); got != "a[31m b" {
		t.Errorf("describe = %q", got)
	}
}
