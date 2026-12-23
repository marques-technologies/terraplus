package cli

import (
	"bytes"
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/testutil"
)

// connect starts "terraplus mcp" on dir and returns a client. When the test ends, it
// checks that the server stopped cleanly and changed no file.
func connect(t *testing.T, dir string, runner schema.Runner) *sdk.ClientSession {
	t.Helper()
	before := testutil.Snapshot(t, dir)
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	var stderr bytes.Buffer
	code := make(chan int, 1)
	go func() {
		a := &app{in: serverIn, out: serverOut, err: &stderr, run: runner}
		code <- a.execute(context.Background(), []string{"mcp", "--chdir", dir})
		serverOut.Close()
	}()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &sdk.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		session.Close()
		if c := <-code; c != exit.OK || stderr.Len() > 0 {
			t.Errorf("exit code = %d, stderr: %s", c, stderr.String())
		}
		if !maps.Equal(before, testutil.Snapshot(t, dir)) {
			t.Error("the server changed the module")
		}
	})
	return session
}

// call returns the text of a tool result and whether it is an error.
func call(t *testing.T, s *sdk.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	r, err := s.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, c := range r.Content {
		b.WriteString(c.(*sdk.TextContent).Text)
	}
	return b.String(), r.IsError
}

func TestMCPTools(t *testing.T) {
	s := connect(t, testutil.Module(t, nil), testutil.Runner)
	list, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked as read-only", tool.Name)
		}
	}
	if got := strings.Join(names, ","); got != "explain,preview_add,search" {
		t.Errorf("tools = %s", got)
	}
}

// The agent must get the same facts as a person in the terminal.
func TestMCPMatchesCLI(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files testutil.Files
		tool  string
		args  map[string]any
		cli   []string
	}{
		{"search", nil, "search", map[string]any{"fragment": "NameSpace"}, []string{"search", "NameSpace"}},
		{"nested path", nil, "explain", map[string]any{"type": "kubernetes_ingress_v1", "path": "spec.rule"}, []string{"explain", "kubernetes_ingress_v1", "spec.rule"}},
		{"data source", nil, "explain", map[string]any{"type": "kubernetes_namespace_v1", "data": true}, []string{"explain", "--data", "kubernetes_namespace_v1"}},
		{"blocks", testutil.Cloud, "explain", map[string]any{"type": "aws_vpc"}, []string{"explain", "aws_vpc"}},
		{"nested attributes", testutil.Cloud, "search", map[string]any{"fragment": "cloudflare"}, []string{"search", "cloudflare"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testutil.Module(t, tt.files)
			got, isError := call(t, connect(t, dir, testutil.Runner), tt.tool, tt.args)
			want := run(t, dir, nil, tt.cli...)
			want.expect(t, exit.OK)
			// Only the hint about the data source differs, because the CLI names a flag.
			got, _, _ = strings.Cut(got, "\nAlso available")
			wantOut, _, _ := strings.Cut(want.out, "\nAlso available")
			if isError || got != wantOut {
				t.Errorf("error = %v\nmcp:\n%s\ncli:\n%s", isError, got, wantOut)
			}
		})
	}
}

func TestMCPErrors(t *testing.T) {
	s := connect(t, testutil.Module(t, nil), testutil.Runner)
	for _, tt := range []struct {
		name, tool string
		args       map[string]any
		want       string
	}{
		{"unknown type", "explain", map[string]any{"type": "aws_vpc"}, "does not exist"},
		{"unknown path", "explain", map[string]any{"type": "kubernetes_namespace_v1", "path": "nope"}, "metadata, timeouts"},
		{"empty fragment", "search", map[string]any{"fragment": " "}, "fragment is empty"},
		{"another directory", "search", map[string]any{"fragment": "x", "dir": "/etc"}, "dir"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, isError := call(t, s, tt.tool, tt.args); !isError || !strings.Contains(got, tt.want) {
				t.Errorf("error = %v: %s", isError, got)
			}
		})
	}
	if got, isError := call(t, s, "search", map[string]any{"fragment": "bucket"}); isError || !strings.Contains(got, "No type contains") {
		t.Errorf("a failed call broke the session: %v: %s", isError, got)
	}
}

func TestMCPNotInitialized(t *testing.T) {
	s := connect(t, testutil.Module(t, testutil.Files{".terraform.lock.hcl": ""}), testutil.Runner)
	if got, isError := call(t, s, "search", map[string]any{"fragment": "x"}); !isError || !strings.Contains(got, "terraform init") {
		t.Errorf("error = %v: %s", isError, got)
	}
}

func TestMCPLoadsSchemaOncePerLock(t *testing.T) {
	loads := 0
	runner := func(ctx context.Context, dir string, lock *schema.Lock) ([]byte, error) {
		loads++
		return testutil.Runner(ctx, dir, lock)
	}
	dir := testutil.Module(t, nil)
	lock := filepath.Join(dir, ".terraform.lock.hcl")
	write := func(version string) {
		if err := os.WriteFile(lock, []byte(testutil.Lock(version)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := connect(t, dir, runner)
	search := map[string]any{"fragment": "namespace"}
	call(t, s, "search", search)
	call(t, s, "explain", map[string]any{"type": "kubernetes_namespace_v1"})
	if loads != 1 {
		t.Errorf("%d loads for the same lock file", loads)
	}
	write("3.5.0")
	if got, _ := call(t, s, "search", search); loads != 2 || !strings.Contains(got, "3.5.0") {
		t.Errorf("%d loads after the lock file changed:\n%s", loads, got)
	}
	write("3.6.0") // connect checks that the server itself changed nothing
}

func TestMCPArguments(t *testing.T) {
	run(t, testutil.Module(t, nil), nil, "mcp", "infra").expect(t, exit.Usage, "--chdir")
}

// preview_add must decide the same as add: same text when it works, same refusal when
// it does not. connect checks that no file changed.
func TestMCPPreviewMatchesAdd(t *testing.T) {
	taken := maps.Clone(testutil.Cloud)
	taken["security_group.tf"] = "# mine\n"
	broken := maps.Clone(testutil.Cloud)
	broken["bad.tf"] = "resource {"
	for _, tt := range []struct {
		name       string
		files      testutil.Files
		typ, label string
		set, expr  []string
		out        string
		code       int
		want       string
	}{
		{"blocks and references", testutil.Cloud, "aws_security_group", "web", []string{"tags.Team=web"}, []string{"vpc_id=aws_vpc.main.id"}, "", exit.OK, "Preview of security_group.tf"},
		{"nested attributes", testutil.Cloud, "cloudflare_ruleset", "r", []string{"kind=zone", "name=n", "phase=ddos_l7", "rules[0].action=block", "rules[0].expression=a"}, nil, "", exit.OK, `no provider "cloudflare" block`},
		{"list of objects", testutil.Cloud, "aws_security_group", "web", []string{"ingress[0].from_port=443"}, nil, "", exit.OK, "Filled with null"},
		{"recipe type from the schema", nil, "kubernetes_namespace_v1", "app", []string{"metadata.name=x"}, nil, "", exit.OK, "Preview of main.tf"},
		{"other file", testutil.Cloud, "aws_security_group", "web", nil, nil, "team.tf", exit.OK, "Preview of team.tf"},
		{"file is taken", taken, "aws_security_group", "web", nil, nil, "", exit.OK, "--out security_group_web.tf"},
		{"already declared", testutil.Cloud, "aws_vpc", "main", []string{"cidr_block=10.0.0.0/16"}, nil, "", exit.OK, "No change needed"},
		{"conflict", testutil.Cloud, "aws_vpc", "main", []string{"cidr_block=10.1.0.0/16"}, nil, "", exit.Conflict, "network.tf:1"},
		{"out is taken", taken, "aws_security_group", "web", nil, nil, "security_group.tf", exit.Conflict, "already exists"},
		{"out in another directory", testutil.Cloud, "aws_security_group", "web", nil, nil, "../x.tf", exit.Usage, "without directories"},
		{"sensitive value", testutil.Cloud, "aws_db_instance", "db", []string{"password=hunter2"}, nil, "", exit.Usage, "is sensitive"},
		{"undeclared reference", testutil.Cloud, "aws_security_group", "web", nil, []string{"vpc_id=aws_vpc.nope.id"}, "", exit.Usage, "can be used: main"},
		{"expression with another argument", testutil.Cloud, "aws_security_group", "web", nil, []string{"name=\"a\"\nvpc_id = \"b\""}, "", exit.Usage, "not a valid expression"},
		{"missing fields", testutil.Cloud, "aws_lambda_function", "f", nil, nil, "", exit.Usage, "function_name, role"},
		{"bad label", testutil.Cloud, "aws_vpc", "1x", nil, nil, "", exit.Usage, "invalid label"},
		{"bad setting", testutil.Cloud, "aws_vpc", "x", []string{"novalue"}, nil, "", exit.Usage, "FIELD=VALUE"},
		{"broken module", broken, "aws_vpc", "x", nil, nil, "", exit.Failure, "bad.tf:1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testutil.Module(t, tt.files)
			args := []string{"add", tt.typ, "--label", tt.label}
			for _, v := range tt.set {
				args = append(args, "--set", v)
			}
			for _, v := range tt.expr {
				args = append(args, "--expr", v)
			}
			if tt.out != "" {
				args = append(args, "--out", tt.out)
			}
			cli := run(t, dir, nil, args...)
			cli.expect(t, tt.code, tt.want)

			got, isError := call(t, connect(t, dir, testutil.Runner), "preview_add",
				map[string]any{"type": tt.typ, "label": tt.label, "set": tt.set, "expr": tt.expr, "out": tt.out})
			want := cli.out
			if tt.code != exit.OK {
				want = strings.TrimSuffix(strings.TrimPrefix(cli.stderr, "error: "), "\n")
			}
			// Only a preview that --write would create says how to create it.
			hint := " The user can create the file with terraplus add, the same arguments and --write."
			if strings.Contains(got, hint) != strings.Contains(want, "(new file, not written)") {
				t.Errorf("hint about --write:\n%s", got)
			}
			got = strings.Replace(got, hint, "", 1)
			if isError != (tt.code != exit.OK) || got != want {
				t.Errorf("error = %v\nmcp:\n%s\ncli:\n%s", isError, got, want)
			}
		})
	}
}

// Previewing dependent resources must give what add would create one at a time.
func TestMCPPreviewBefore(t *testing.T) {
	type resource struct {
		typ, label string
		set, expr  []string
		out        string
	}
	input := func(r resource) map[string]any {
		return map[string]any{"type": r.typ, "label": r.label, "set": r.set, "expr": r.expr, "out": r.out}
	}
	empty := testutil.Files{"network.tf": ""}
	for name, content := range testutil.Cloud {
		if name != "network.tf" {
			empty[name] = content
		}
	}
	vpc := resource{typ: "aws_vpc", label: "new", set: []string{"cidr_block=10.1.0.0/16"}}
	group := resource{typ: "aws_security_group", label: "web", expr: []string{"vpc_id=aws_vpc.new.id"}}

	for _, tt := range []struct {
		name      string
		files     testutil.Files
		resources []resource
		created   int
	}{
		{"one needs another", testutil.Cloud, []resource{vpc, group}, 2},
		{"first resources of a module", empty, []resource{vpc, group}, 2},
		{"chain with other files", testutil.Cloud, []resource{
			{typ: "aws_vpc", label: "new", set: vpc.set, out: "a.tf"},
			{typ: "aws_vpc", label: "other", set: vpc.set, expr: []string{"tags.Peer=aws_vpc.new.id"}},
			{typ: "aws_security_group", label: "web", expr: []string{"vpc_id=aws_vpc.other.id"}},
		}, 3},
		{"already declared", testutil.Cloud, []resource{
			{typ: "aws_vpc", label: "main", set: []string{"cidr_block=10.0.0.0/16"}},
			{typ: "aws_security_group", label: "web", expr: []string{"vpc_id=aws_vpc.main.id"}},
		}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testutil.Module(t, tt.files)
			last := len(tt.resources) - 1
			args := input(tt.resources[last])
			var before []map[string]any
			for _, r := range tt.resources[:last] {
				before = append(before, input(r))
			}
			args["before"] = before
			got, isError := call(t, connect(t, dir, testutil.Runner), "preview_add", args)
			if isError {
				t.Fatal(got)
			}

			written := testutil.Module(t, tt.files)
			old := testutil.Snapshot(t, written)
			for _, r := range tt.resources {
				cli := []string{"add", r.typ, "--label", r.label, "--write"}
				for _, v := range r.set {
					cli = append(cli, "--set", v)
				}
				for _, v := range r.expr {
					cli = append(cli, "--expr", v)
				}
				if r.out != "" {
					cli = append(cli, "--out", r.out)
				}
				execute(written, nil, testutil.Runner, cli...).expect(t, exit.OK)
			}
			created := 0
			for file, content := range testutil.Snapshot(t, written) {
				if _, ok := old[file]; ok {
					continue
				}
				created++
				if !strings.Contains(got, "Preview of "+filepath.Base(file)+" (new file, not written)\n\n"+content) {
					t.Errorf("no preview of %s:\n%s\ngot:\n%s", file, content, got)
				}
			}
			if created != tt.created || strings.Count(got, "Preview of ") != created {
				t.Errorf("%d files created, want %d; previews:\n%s", created, tt.created, got)
			}
		})
	}
}

func TestMCPPreviewBeforeRefusals(t *testing.T) {
	s := connect(t, testutil.Module(t, testutil.Cloud), testutil.Runner)
	group := func(before ...map[string]any) map[string]any {
		return map[string]any{"type": "aws_security_group", "label": "web", "expr": []string{"vpc_id=aws_vpc.new.id"}, "before": before}
	}
	vpc := func(label, cidr, out string) map[string]any {
		return map[string]any{"type": "aws_vpc", "label": label, "set": []string{"cidr_block=" + cidr}, "out": out}
	}
	for _, tt := range []struct {
		name string
		args map[string]any
		want []string
	}{
		{"error in the first", group(map[string]any{"type": "aws_vpc", "label": "new", "set": []string{"nope=1"}}), []string{"before, aws_vpc.new:", `"nope"`}},
		{"sensitive value", group(map[string]any{"type": "aws_db_instance", "label": "db", "set": []string{"password=hunter2"}}), []string{"before, aws_db_instance.db:", "is sensitive"}},
		{"same address, other content", group(vpc("new", "10.1.0.0/16", ""), vpc("new", "10.2.0.0/16", "")), []string{"already declared at vpc.tf:1"}},
		{"same file", group(vpc("new", "10.1.0.0/16", ""), vpc("other", "10.2.0.0/16", "")), []string{"before, aws_vpc.other:", "--out vpc_other.tf"}},
		{"same out", group(vpc("new", "10.1.0.0/16", "a.tf"), vpc("other", "10.2.0.0/16", "a.tf")), []string{"a.tf already exists"}},
		{"wrong order", group(map[string]any{"type": "aws_security_group", "label": "x", "expr": []string{"vpc_id=aws_vpc.new.id"}}, vpc("new", "10.1.0.0/16", "")), []string{"before, aws_security_group.x:", "not declared"}},
		{"nested before", group(map[string]any{"type": "aws_vpc", "label": "new", "before": []any{}}), []string{"before"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, isError := call(t, s, "preview_add", tt.args)
			for _, want := range tt.want {
				if !isError || !strings.Contains(got, want) {
					t.Errorf("error = %v, want %q: %s", isError, want, got)
				}
			}
		})
	}
	// The previews above must not stay in memory.
	if _, isError := call(t, s, "preview_add", group(vpc("new", "10.1.0.0/16", ""))); isError {
		t.Error("a valid call was refused")
	}
	if got, isError := call(t, s, "preview_add", group()); !isError || !strings.Contains(got, "aws_vpc.new is not declared") {
		t.Errorf("a planned resource was remembered: %s", got)
	}
}
