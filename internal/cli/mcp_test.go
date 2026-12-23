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
	if got := strings.Join(names, ","); got != "explain,search" {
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
