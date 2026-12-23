package build_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terra-plus/terraplus/internal/build"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/testutil"
)

func block(t *testing.T, typ string) *tfjson.SchemaBlock {
	t.Helper()
	ix, err := schema.Load(context.Background(), testutil.Module(t, testutil.Cloud), testutil.Runner)
	if err != nil {
		t.Fatal(err)
	}
	return ix.Find(typ, schema.Managed)[0].Block
}

func settings(pairs ...string) []build.Setting {
	var out []build.Setting
	for i := 0; i < len(pairs); i += 2 {
		path, expr := strings.CutPrefix(pairs[i], "@")
		out = append(out, build.Setting{Path: path, Value: pairs[i+1], Expr: expr})
	}
	return out
}

func TestWriteTypes(t *testing.T) {
	f := hclwrite.NewEmptyFile()
	err := build.Write(f.Body(), block(t, "aws_lambda_function"), settings(
		"function_name", `quote " and ${interp}`, "@role", "aws_iam_role.x.arn", "timeout", "30", "publish", "true",
		"layers", `["a", "b"]`, "environment.variables.for", "x", "environment.variables.LOG", "info",
		"vpc_config.subnet_ids", "[]", "@vpc_config.security_group_ids", "[aws_security_group.a.id, var.b]"))
	if err != nil {
		t.Fatal(err)
	}
	want := `function_name = "quote \" and $${interp}"
role          = aws_iam_role.x.arn
layers        = ["a", "b"]
publish       = true
timeout       = 30

environment {
  variables = {
    LOG   = "info"
    "for" = "x"
  }
}

vpc_config {
  security_group_ids = [aws_security_group.a.id, var.b]
  subnet_ids         = []
}
`
	if got := string(hclwrite.Format(f.Bytes())); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSettingErrors(t *testing.T) {
	b := block(t, "aws_lambda_function")
	for _, tt := range []struct {
		settings []build.Setting
		want     string
	}{
		{settings("timeout", "soon"), "type number"},
		{settings("layers", "a"), "type list(string)"},
		{settings("function_name.x", "a"), "single value"},
		{settings("layers[0]", "a"), "whole list"},
		{settings("environment", "a"), "is a block"},
		{settings("environment[x].variables", "{}"), "invalid index"},
		{settings("environment[1].variables.A", "b"), "at most|from 0"},
		{settings("timeout", "1", "timeout", "2"), "more than once"},
		{settings("environment.variables", "{}", "environment.variables.A", "b"), "in parts"},
		{settings("function_name", "\xff"), "UTF-8"},
		{settings("@role", "a b"), "not a valid expression"},
	} {
		_, err := build.Missing(b, tt.settings)
		if err == nil {
			t.Errorf("%v: no error", tt.settings)
			continue
		}
		ok := false
		for w := range strings.SplitSeq(tt.want, "|") {
			ok = ok || strings.Contains(err.Error(), w)
		}
		if !ok {
			t.Errorf("%v: %v", tt.settings, err)
		}
	}
}

func TestListOfObjects(t *testing.T) {
	const note = "ingress.description, ingress.ipv6_cidr_blocks, ingress.prefix_list_ids, ingress.security_groups, ingress.self."
	want := `ingress = [{
  cidr_blocks      = ["10.0.0.0/16"]
  description      = null
  from_port        = 5432
  ipv6_cidr_blocks = null
  prefix_list_ids  = null
  protocol         = "tcp"
  security_groups  = null
  self             = null
  to_port          = 5432
}]
`
	b := block(t, "aws_security_group")
	for _, s := range [][]build.Setting{
		settings("ingress", `[{from_port=5432, to_port=5432, protocol="tcp", cidr_blocks=["10.0.0.0/16"]}]`),
		settings("ingress[0].from_port", "5432", "ingress[0].to_port", "5432", "ingress[0].protocol", "tcp", "ingress[0].cidr_blocks", `["10.0.0.0/16"]`),
	} {
		f := hclwrite.NewEmptyFile()
		if err := build.Write(f.Body(), b, s); err != nil {
			t.Fatal(err)
		}
		if got := string(hclwrite.Format(f.Bytes())); got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
		if got := build.NullNote(b, s); !strings.Contains(got, note) {
			t.Errorf("note = %q", got)
		}
	}
	all := settings("ingress", `[{cidr_blocks=[], description=null, from_port=1, ipv6_cidr_blocks=[], prefix_list_ids=[], protocol="tcp", security_groups=[], self=false, to_port=1}]`)
	for _, s := range [][]build.Setting{all, settings("ingress", "[]"), settings("name", "x"), settings("tags.A", "b")} {
		if got := build.NullNote(b, s); got != "" {
			t.Errorf("%v: note = %q", s, got)
		}
	}
	// Each item keeps its own fields, and references work in one field.
	s := settings("ingress[1].from_port", "2", "@ingress[0].security_groups", "[aws_security_group.a.id]", "egress", "[{to_port=3}]")
	f := hclwrite.NewEmptyFile()
	if err := build.Write(f.Body(), b, s); err != nil {
		t.Fatal(err)
	}
	got := string(f.Bytes())
	if strings.Count(got, "self") != 3 || !strings.Contains(got, "[aws_security_group.a.id]") {
		t.Errorf("got:\n%s", got)
	}

	for _, tt := range []struct {
		settings []build.Setting
		want     string
	}{
		{settings("ingress", `[{from_prot=1}]`), `no attribute "from_prot". Available: cidr_blocks,`},
		{settings("ingress", `[{from_port=1}, {from_port=2, sefl=true}]`), `no attribute "sefl"`},
		{settings("ingress[0].from_prot", "1"), "cidr_blocks, description"},
		{settings("ingress", "[{}]"), "empty object"},
		{settings("ingress", "abc"), `such as [{cidr_blocks = ["a", "b"], description = "value"}]`},
		{settings("ingress", "[1]"), "needs a value of type set(object("},
		{settings("ingress", `[{from_port="x"}]`), "number"},
		{settings("ingress[0].from_port", "x"), "type number"},
		{settings("ingress[1].from_port", "1"), "from 0"},
		{settings("ingress", "[]", "ingress[0].from_port", "1"), "in parts"},
		{settings("ingress[0].from_port", "1", "ingress", "[]"), "in parts"},
	} {
		if _, err := build.Missing(b, tt.settings); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%v: %v", tt.settings, err)
		}
	}
	// The suggested value must work.
	if _, err := build.Missing(b, settings("ingress", `[{cidr_blocks = ["a", "b"], description = "value"}]`)); err != nil {
		t.Error(err)
	}
}

func TestMissingFollowsBlocks(t *testing.T) {
	b := block(t, "aws_lambda_function")
	got, err := build.Missing(b, settings("vpc_config.subnet_ids", "[]"))
	if err != nil || strings.Join(got, ",") != "function_name,role,vpc_config.security_group_ids" {
		t.Errorf("missing = %v, %v", got, err)
	}
}

func TestOptionalFieldsExist(t *testing.T) {
	for _, typ := range []string{"aws_lambda_function", "aws_db_instance", "cloudflare_ruleset", "cloudflare_dns_record"} {
		b := block(t, typ)
		list := build.Optional(b, 3)
		if len(list) == 0 {
			t.Errorf("%s has no optional fields", typ)
		}
		for _, path := range list {
			if build.Attribute(b, path) == nil {
				t.Errorf("%s: %s not found", typ, path)
			}
		}
	}
}
