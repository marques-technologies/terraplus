package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/mcp"
)

func (a *app) mcp() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Let a coding agent look up providers and preview resources, over MCP",
		Long: `Run a Model Context Protocol server on standard input and output, for a coding agent
to start. It offers search, explain and a preview of add for the module in --chdir,
and no other directory. It never writes files.`,
		Example: "  terraplus mcp --chdir infra",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usagef("mcp takes no arguments. Choose the module with --chdir")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if a.ui != nil {
				fmt.Fprintln(a.err, "Waiting for an MCP client on standard input. Press Ctrl+C to stop.")
			}
			return mcp.Serve(cmd.Context(), a.dir, version(), a.run, a.in, nopCloser{a.out})
		},
	}
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
