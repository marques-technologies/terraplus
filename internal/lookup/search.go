// Package lookup prints what the provider schema says about types. The CLI and the MCP
// server share it, so both give the same facts.
package lookup

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/terra-plus/terraplus/internal/module"
	"github.com/terra-plus/terraplus/internal/schema"
)

// Table prints one line for each type.
func Table(w io.Writer, entries []schema.Entry) error {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "TYPE\tKIND\tPROVIDER\tVERSION\tNOTE")
	for _, e := range entries {
		note := ""
		if e.Block.Deprecated {
			note = "deprecated"
		}
		fmt.Fprintf(t, "%s\t%s\t%s\t%s\t%s\n", e.Type, e.Kind, module.ShortSource(e.Source), e.Version, note)
	}
	return t.Flush()
}
