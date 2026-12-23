package cli

import (
	"maps"
	"strings"
	"testing"

	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/testutil"
	"github.com/terra-plus/terraplus/internal/ui/uitest"
)

var addCount = []string{"add", "aws_vpc", "--label", "many", "--count", "2", "--expr", `cidr_block="10.${count.index}.0.0/16"`}

func TestAddCountAndForEach(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	run(t, dir, nil, addCount...).expect(t, exit.OK, `resource "aws_vpc" "many" {
  count = 2

  cidr_block = "10.${count.index}.0.0/16"
}
`, "Refer to one as aws_vpc.many[0].")
	run(t, dir, nil, "add", "aws_vpc", "--label", "each", "--for-each", `{ a = "10.1.0.0/16" }`, "--expr", "cidr_block=each.value", "--expr", "tags.Name=each.key").
		expect(t, exit.OK, `for_each = { a = "10.1.0.0/16" }`, "cidr_block = each.value", `aws_vpc.each["key"]`)
	run(t, dir, nil, "add", "--data", "aws_vpc", "--label", "many", "--for-each", `toset(["a", "b"])`, "--expr", "tags.Name=each.key").
		expect(t, exit.OK, `data "aws_vpc" "many" {`, `for_each = toset(["a", "b"])`, `data.aws_vpc.many["key"]`)

	execute(dir, nil, testutil.Runner, append(addCount, "--write")...).expect(t, exit.OK, "Created vpc.tf")
	run(t, dir, nil, addCount...).expect(t, exit.OK, "already declared at vpc.tf:1 with the same content")
	for _, id := range []string{"aws_vpc.many[0].id", "aws_vpc.many[*].id"} {
		run(t, dir, nil, "add", "aws_security_group", "--label", "web", "--expr", "vpc_id="+id).expect(t, exit.OK, "vpc_id = "+id)
	}
}

func TestAddCountAndForEachRefusals(t *testing.T) {
	files := maps.Clone(testutil.Cloud)
	files["many.tf"] = "resource \"aws_vpc\" \"many\" {\n  count = 2\n}\ndata \"aws_vpc\" \"each\" {\n  for_each = toset([])\n}\n"
	dir := testutil.Module(t, files)
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--count", "2", "--for-each", "toset([])"}, exit.Usage, "not both"},
		{[]string{"--for-each", `["a"]`}, exit.Usage, `use toset(["a"])`},
		{[]string{"--count", ""}, exit.Usage, "--count is empty"},
		{[]string{"--count", "a b"}, exit.Usage, "not a valid expression"},
		{[]string{"--count", "count.index"}, exit.Usage, "use --count"},
		{[]string{"--count", "2", "--expr", "name=each.key"}, exit.Usage, "use --for-each"},
		{[]string{"--for-each", "toset([each.key])"}, exit.Usage, "use --for-each"},
		{[]string{"--expr", "name=self.id"}, exit.Usage, "self is not available"},
		{[]string{"--count", "var.nope"}, exit.Usage, "var.nope is not declared"},
		{[]string{"--expr", "vpc_id=aws_vpc.many.id"}, exit.Usage, "give one, as aws_vpc.many[0]"},
		{[]string{"--expr", "vpc_id=data.aws_vpc.each.id"}, exit.Usage, `as data.aws_vpc.each[0] or data.aws_vpc.each["key"]`},
	} {
		run(t, dir, nil, append([]string{"add", "aws_security_group", "--label", "x"}, tt.args...)...).expect(t, tt.code, tt.want)
	}
	run(t, dir, nil, "add", "aws_vpc", "--label", "many", "--count", "3").expect(t, exit.Conflict, "many.tf:1")
}

func TestAddInteractiveWithCount(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	run(t, dir, uitest.Script{
		"aws_lambda_function: Block label":   "fn",
		"aws_lambda_function: function_name": `="fn-${count.index}"`,
		"aws_lambda_function: role":          "=aws_vpc.main.arn",
		"Configure optional fields":          "no",
		"Create lambda_function.tf?":         "no",
	}, "add", "aws_lambda_function", "--count", "2").expect(t, exit.OK, "count = 2", `function_name = "fn-${count.index}"`)
}

func TestMCPPreviewCountAndForEach(t *testing.T) {
	s := connect(t, testutil.Module(t, testutil.Cloud), testutil.Runner)
	vpc := map[string]any{"type": "aws_vpc", "label": "many", "for_each": `toset(["a"])`, "expr": []string{"tags.Name=each.key"}}
	got, isError := call(t, s, "preview_add", map[string]any{"type": "aws_security_group", "label": "web", "count": "2",
		"expr": []string{`vpc_id=aws_vpc.many["a"].id`, `name="web-${count.index}"`}, "before": []any{vpc}})
	if isError || !strings.Contains(got, `for_each = toset(["a"])`) || !strings.Contains(got, "count = 2") {
		t.Errorf("error = %v:\n%s", isError, got)
	}
	got, isError = call(t, s, "preview_add", map[string]any{"type": "aws_security_group", "label": "web",
		"expr": []string{"vpc_id=aws_vpc.many.id"}, "before": []any{vpc}})
	if !isError || !strings.Contains(got, "does not guess which instance") {
		t.Errorf("error = %v: %s", isError, got)
	}
}
