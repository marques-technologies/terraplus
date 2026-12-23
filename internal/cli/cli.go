// Package cli connects the terminal commands to the internal packages.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/lookup"
	"github.com/terra-plus/terraplus/internal/registry"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/terraform"
	"github.com/terra-plus/terraplus/internal/text"
	"github.com/terra-plus/terraplus/internal/ui"
	"github.com/terra-plus/terraplus/internal/wizard"
	"golang.org/x/term"
)

type app struct {
	in       io.ReadCloser // only mcp reads it directly
	out, err io.Writer
	run      schema.Runner
	wizard   wizard.New // terminal, output and schema are filled in by the command
	ui       ui.UI      // nil without an interactive terminal
	dir      string
}

// Main runs the CLI and returns the exit code.
func Main(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	a := &app{
		in:  stdin,
		out: stdout,
		err: stderr,
		run: schema.Stored(schema.Terraform),
		wizard: wizard.New{
			Registry:  registry.Default(),
			Available: func() error { _, err := terraform.Find(); return err },
			Install:   terraform.Init,
			Validate:  terraform.Validate,
			Schema:    schema.Terraform, // its temporary module never repeats: nothing to cache
		},
	}
	if out, ok := stdout.(*os.File); ok && term.IsTerminal(int(stdin.Fd())) && term.IsTerminal(int(out.Fd())) {
		a.ui = ui.Terminal{In: stdin, Out: out}
	}
	return a.execute(ctx, args)
}

func (a *app) execute(ctx context.Context, args []string) int {
	started := false // before any command runs, every error is about arguments
	root := a.root(&started)
	root.SetArgs(args)
	root.SetOut(a.out)
	root.SetErr(a.err)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return exit.OK
	}
	fmt.Fprintf(a.err, "error: %s\n", text.Clean(err.Error()))
	var e *exit.Error
	if !started && !errors.As(err, &e) {
		return exit.Usage
	}
	return exit.Code(err)
}

func (a *app) root(started *bool) *cobra.Command {
	root := &cobra.Command{
		Use:   "terraplus",
		Short: "Look up and generate Terraform resources in the terminal",
		Long: `terra+ looks up the resources of the providers your module uses, and generates the
HCL of new ones. It works with any provider of the Terraform Registry.

Files are created only after you confirm or with --write, and existing ones are never
changed. No command runs a plan or applies anything. Lookups start the plugins
installed in .terraform: use it in directories you trust.`,
		Version:           version(),
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRun:  func(*cobra.Command, []string) { *started = true },
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
	}
	root.PersistentFlags().StringVar(&a.dir, "chdir", ".", "module directory")
	root.AddCommand(a.search(), a.explain(), a.add(), a.new(), a.mcp())
	return root
}

func (a *app) search() *cobra.Command {
	return &cobra.Command{
		Use:     "search FRAGMENT",
		Short:   "Find resources and data sources by type",
		Example: "  terraplus search namespace",
		Args:    exactArgs("FRAGMENT"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ix, err := schema.Load(cmd.Context(), a.dir, a.run)
			if err != nil {
				return err
			}
			hits := ix.Search(args[0])
			if len(hits) == 0 {
				fmt.Fprintf(a.err, "No type contains %q in this module's providers.\n", args[0])
				return nil
			}
			return lookup.Table(a.out, hits)
		},
	}
}

func (a *app) explain() *cobra.Command {
	var data bool
	cmd := &cobra.Command{
		Use:   "explain TYPE [PATH]",
		Short: "Explain the fields of a type, required ones first",
		Example: `  terraplus explain kubernetes_namespace_v1
  terraplus explain kubernetes_deployment_v1 spec.template
  terraplus explain --data kubernetes_namespace_v1`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return exit.Usagef("give a TYPE and, optionally, a PATH of blocks")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ix, err := schema.Load(cmd.Context(), a.dir, a.run)
			if err != nil {
				return err
			}
			path := ""
			if len(args) == 2 {
				path = args[1]
			}
			more, err := lookup.Explain(a.out, ix, args[0], path, data)
			if err != nil {
				return err
			}
			if more {
				fmt.Fprintf(a.out, "\nAlso available as a data source, to read an object that already exists:\n  terraplus explain --data %s\n", args[0])
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&data, "data", false, "explain the data source instead of the resource")
	return cmd
}

func exactArgs(name string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return exit.Usagef("give exactly one argument: %s", name)
		}
		return nil
	}
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
