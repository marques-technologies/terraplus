package cli

import (
	"maps"
	"strings"
	"testing"

	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/testutil"
	"github.com/terra-plus/terraplus/internal/ui/uitest"
)

const dataBlock = `data "aws_vpc" "main" {
  tags = {
    Name = "main"
  }
}
`

var addData = []string{"add", "--data", "aws_vpc", "--label", "main", "--set", "tags.Name=main"}

func TestAddDataSource(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	// resource "aws_vpc" "main" already exists: it is another address.
	run(t, dir, nil, addData...).expect(t, exit.OK, "Preview of data_vpc.tf (new file, not written)\n\n"+dataBlock,
		"A data source only reads. Refer to it as data.aws_vpc.main.")
	run(t, dir, nil, "add", "--data", "aws_ami", "--label", "u", "--set", "most_recent=true", "--set", `owners=["099720109477"]`,
		"--set", "filter[0].name=name", "--set", `filter[0].values=["ubuntu*"]`).
		expect(t, exit.OK, `data "aws_ami" "u" {`, "  filter {\n", "most_recent = true")
	run(t, dir, nil, "add", "--data", "cloudflare_zone", "--label", "z", "--set", "filter.name=example.com").
		expect(t, exit.OK, "filter = {\n    name = \"example.com\"\n  }", "data_zone.tf")

	execute(dir, nil, testutil.Runner, append(addData, "--write")...).expect(t, exit.OK, "Created data_vpc.tf")
	run(t, dir, nil, addData...).expect(t, exit.OK, "data.aws_vpc.main is already declared at data_vpc.tf:1 with the same content")
	run(t, dir, nil, "add", "aws_security_group", "--label", "web", "--expr", "vpc_id=data.aws_vpc.main.id").
		expect(t, exit.OK, "vpc_id = data.aws_vpc.main.id")
}

func TestAddDataSourceRefusals(t *testing.T) {
	files := maps.Clone(testutil.Cloud)
	files["data.tf"] = dataBlock
	dir := testutil.Module(t, files)
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--data", "aws_vpc", "--label", "main", "--set", "tags.Name=other"}, exit.Conflict, "data.aws_vpc.main is already declared at data.tf:1"},
		{[]string{"aws_ami", "--label", "x"}, exit.Usage, "It is a data source: use --data"},
		{[]string{"--data", "aws_security_group", "--label", "x"}, exit.Usage, "It is a resource: remove --data"},
		{[]string{"--data", "aws_nothing", "--label", "x"}, exit.Usage, "Try terraplus search"},
		{[]string{"--data", "aws_ssm_parameter", "--label", "x"}, exit.Usage, "missing required fields: name"},
		{[]string{"--data", "aws_ssm_parameter", "--label", "x", "--set", "name=n", "--set", "value=v"}, exit.Usage, "computed"},
		{[]string{"aws_security_group", "--label", "x", "--expr", "vpc_id=data.aws_vpc.nope.id"}, exit.Usage, "data.aws_vpc.nope is not declared"},
	} {
		run(t, dir, nil, append([]string{"add"}, tt.args...)...).expect(t, tt.code, tt.want)
	}
}

func TestAddInteractiveDataSource(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	run(t, dir, uitest.Script{
		"Select a data source":           "aws_ssm_parameter",
		"aws_ssm_parameter: Block label": "ami",
		"aws_ssm_parameter: name":        "/aws/ami",
		"Configure optional fields":      "no",
		"Create data_ssm_parameter.tf?":  "no",
	}, "add", "--data").expect(t, exit.OK, `data "aws_ssm_parameter" "ami" {`, "Nothing was written")
}

func TestMCPPreviewDataSource(t *testing.T) {
	s := connect(t, testutil.Module(t, testutil.Cloud), testutil.Runner)
	vpc := map[string]any{"type": "aws_vpc", "label": "shared", "set": []string{"tags.Name=shared"}, "data": true}
	got, isError := call(t, s, "preview_add", map[string]any{"type": "aws_security_group", "label": "web",
		"expr": []string{"vpc_id=data.aws_vpc.shared.id"}, "before": []any{vpc}})
	if isError || !strings.Contains(got, `data "aws_vpc" "shared" {`) || !strings.Contains(got, "vpc_id = data.aws_vpc.shared.id") {
		t.Errorf("error = %v:\n%s", isError, got)
	}
	got, isError = call(t, s, "preview_add", map[string]any{"type": "aws_security_group", "label": "web",
		"before": []any{map[string]any{"type": "aws_ssm_parameter", "label": "x", "data": true}}})
	if !isError || !strings.Contains(got, "before, data.aws_ssm_parameter.x:") {
		t.Errorf("error = %v: %s", isError, got)
	}
}
