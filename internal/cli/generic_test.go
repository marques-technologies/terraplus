package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/testutil"
	"github.com/terra-plus/terraplus/internal/ui/uitest"
)

func TestAddAnyProvider(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	run(t, dir, nil, "add", "aws_security_group", "--label", "web", "--expr", "vpc_id=aws_vpc.main.id",
		"--set", "tags.Team=web", "--set", "tags.app.kubernetes.io/name=x").expect(t, exit.OK, `Preview of security_group.tf (new file, not written)

resource "aws_security_group" "web" {
  tags = {
    Team                     = "web"
    "app.kubernetes.io/name" = "x"
  }
  vpc_id = aws_vpc.main.id
}
`, "hashicorp/aws 6.75.0, which can omit rules")
	run(t, dir, nil, "add", "cloudflare_ruleset", "--label", "r", "--set", "kind=zone", "--set", "name=n", "--set", "phase=ddos_l7",
		"--set", "rules[0].action=block", "--set", "rules[0].expression=a", "--set", "rules[1].action=log", "--set", "rules[1].expression=b", "--set", "rules[1].enabled=true").
		expect(t, exit.OK, "enabled    = true", `no provider "cloudflare" block`)
	run(t, dir, nil, "add", "aws_db_instance", "--label", "db", "--set", "instance_class=db.t4g.micro", "--expr", "password=var.db_password").
		expect(t, exit.OK, "= var.db_password")
	run(t, dir, nil, "add", "aws_security_group", "--label", "web", "--set", "ingress[0].from_port=443", "--set", "ingress[0].to_port=443",
		"--set", "ingress[0].protocol=tcp", "--expr", "ingress[0].cidr_blocks=[aws_vpc.main.cidr_block]").
		expect(t, exit.OK, "cidr_blocks      = [aws_vpc.main.cidr_block]", "self             = null",
			"Filled with null", "ingress.description, ingress.ipv6_cidr_blocks, ingress.prefix_list_ids, ingress.security_groups, ingress.self. Check")
}

func TestAddAnyProviderRefusals(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"aws_lambda_function", "--label", "f"}, "missing required fields: function_name, role"},
		{[]string{"aws_vpc"}, "missing arguments: --label"},
		{[]string{"aws_vpc", "--label", "x", "--set", "nope=1"}, `no "nope"`},
		{[]string{"aws_vpc", "--label", "x", "--set", "arn=1"}, "computed"},
		{[]string{"aws_vpc", "--label", "x", "--name", "y"}, "--name does not apply"},
		{[]string{"aws_vpc", "--label", "x", "--set", "novalue"}, "FIELD=VALUE"},
		{[]string{"aws_db_instance", "--label", "x", "--set", "password=hunter2"}, "sensitive"},
		{[]string{"aws_security_group", "--label", "x", "--expr", "vpc_id=aws_vpc.nope.id"}, "can be used: main"},
		{[]string{"aws_security_group", "--label", "x", "--set", "ingress=[{from_prot=443}]"}, `no attribute "from_prot"`},
		{[]string{"aws_security_group", "--label", "x", "--set", "ingress=[{}]"}, "empty object"},
		{[]string{"aws_security_group", "--label", "x", "--expr", "name=var.nope"}, "var.nope is not declared"},
		{[]string{"aws_security_group", "--label", "x", "--expr", "name=\"a\"\nvpc_id = \"b\""}, "not a valid expression"},
		{[]string{"aws_security_group", "--label", "x", "--expr", "name=count.index"}, "does not generate count"},
		{[]string{"google_project", "--label", "x"}, `does not declare the provider "google"`},
		{[]string{"terraform_data", "--label", "x"}, "built into Terraform"},
	} {
		code := exit.Usage
		if strings.HasPrefix(tt.args[0], "google") {
			code = exit.Failure
		}
		run(t, dir, nil, append([]string{"add"}, tt.args...)...).expect(t, code, tt.want)
	}
}

func TestAliasNextToDefaultProvider(t *testing.T) {
	files := testutil.Files{"b.tf": "provider \"kubernetes\" {\n  alias = \"b\"\n}\n"}
	run(t, testutil.Module(t, files), nil, add...).expect(t, exit.OK, "Preview of main.tf")
}

func TestOccupiedFileSuggestsAnother(t *testing.T) {
	files := testutil.Files{"main.tf": "# a\n", "namespaces.tf": "# b\n"}
	run(t, testutil.Module(t, files), nil, add...).expect(t, exit.OK, "--out namespaces_app.tf")
}

func TestUntestedVersionCanUseTheSchema(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{".terraform.lock.hcl": testutil.Lock("3.5.0")})
	run(t, dir, nil, add...).expect(t, exit.Failure, "--set")
	run(t, dir, nil, "add", "kubernetes_namespace_v1", "--label", "app", "--set", "metadata.name=x").expect(t, exit.OK, `name = "x"`)
}

func TestAddInteractive(t *testing.T) {
	dir := testutil.Module(t, testutil.Files{"main.tf": block})
	configMap := uitest.Script{
		"kubernetes_config_map_v1: Block label": "config",
		"kubernetes_config_map_v1: Name in":     "app-config",
		"Entry 1":                               "LOG_LEVEL=info",
	}
	execute(dir, configMap, testutil.Runner, "add", "kubernetes_config_map_v1").expect(t, exit.OK, "Created configmaps.tf")
	if got, _ := os.ReadFile(filepath.Join(dir, "configmaps.tf")); string(got) != configMapBlock {
		t.Errorf("configmaps.tf = %s", got)
	}

	// Complete arguments never ask, even in a terminal.
	if r := run(t, dir, uitest.Script{}, add...); strings.Contains(r.out, "?") {
		t.Errorf("asked:\n%s", r.out)
	}
	run(t, dir, uitest.Script{"kubernetes_namespace_v1: Name in": "CANCEL", "kubernetes_namespace_v1: Block": "x"}, "add", "kubernetes_namespace_v1").
		expectError(t, exit.Failure, "canceled")
}

func TestAddInteractiveAnyProvider(t *testing.T) {
	dir := testutil.Module(t, testutil.Cloud)
	answers := uitest.Script{
		"Select a resource":                                  "aws_lambda_function",
		"aws_lambda_function: Block label":                   "fn",
		"aws_lambda_function: function_name":                 "==odd",
		"aws_lambda_function: role":                          "=aws_vpc.main.arn",
		"Configure optional fields":                          "yes",
		"Optional fields":                                    "timeout,vpc_config.subnet_ids",
		"aws_lambda_function: timeout":                       "30",
		"aws_lambda_function: vpc_config.subnet_ids":         `["a"]`,
		"aws_lambda_function: vpc_config.security_group_ids": `["b"]`,
		"Create lambda_function.tf?":                         "no",
	}
	run(t, dir, answers, "add").expect(t, exit.OK, `function_name = "=odd"`, "role          = aws_vpc.main.arn", "timeout       = 30",
		`security_group_ids = ["b"]`, "Nothing was written")
}
