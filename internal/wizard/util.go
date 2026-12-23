package wizard

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/marques-technologies/terraplus/internal/exit"
)

var hclStart = hcl.InitialPos

// rawTokens copies the tokens of a type expression that was already parsed.
func rawTokens(expr string) hclwrite.Tokens {
	f, diags := hclwrite.ParseConfig([]byte("x = "+expr+"\n"), "", hclStart)
	if diags.HasErrors() {
		return nil
	}
	return f.Body().GetAttribute("x").Expr().BuildTokens(nil)
}

// CheckText refuses empty text and control characters.
func CheckText(what string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
			return exit.Usagef("invalid %s %q: it cannot be empty or contain control characters", what, s)
		}
		return nil
	}
}
