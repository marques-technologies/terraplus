package build_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/marques-technologies/terraplus/internal/build"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/testutil"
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
