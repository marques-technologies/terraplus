package recipe

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

// Every value must come back unchanged when the generated HCL is evaluated.
func TestEntriesAreData(t *testing.T) {
	want := map[string]string{
		"QUOTES":   `say "hi" \ bye`,
		"INTERP":   "${var.secret} %{ if true }x%{ endif }",
		"LINES":    "a\nb\tc\r\n",
		"EMPTY":    "",
		"EQUALS":   "a=b=c",
		"app.conf": "x",
		"for":      "keyword",
		"null":     "keyword",
		"1":        "number",
		"UNICODE":  "ação 🚀",
	}
	c := Fixed{Kind: ConfigMapType, Values: map[string]string{"label": "x", "name": "x"}}
	for k, v := range want {
		c.Entries = append(c.Entries, Entry{k, v})
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	body := hclwrite.NewEmptyFile()
	find(ConfigMapType).write(c, body.Body())
	src := body.Bytes()
	f, diags := hclsyntax.ParseConfig(src, "x.tf", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatalf("%v\n%s", diags, src)
	}
	v, diags := f.Body.(*hclsyntax.Body).Attributes["data"].Expr.Value(nil)
	if diags.HasErrors() {
		t.Fatal(diags)
	}
	got := v.AsValueMap()
	if len(got) != len(want) {
		t.Errorf("got %d entries", len(got))
	}
	for k, w := range want {
		if g, ok := got[k]; !ok || g.AsString() != w {
			t.Errorf("%s = %#v, want %q", k, g, w)
		}
	}
}
