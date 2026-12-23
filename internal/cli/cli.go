// Package cli connects the terminal commands to the internal packages.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"text/tabwriter"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type app struct {
	in          *bufio.Reader
	out, err    io.Writer
	interactive bool
	run         schema.Runner
	dir         string
}

// Main runs the CLI and returns the exit code.
func Main(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := &app{
		in:          bufio.NewReader(stdin),
		out:         stdout,
		err:         stderr,
		interactive: term.IsTerminal(int(stdin.Fd())),
		run:         schema.Terraform,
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
	fmt.Fprintf(a.err, "error: %s\n", clean(err.Error()))
	var e *exit.Error
	if !started && !errors.As(err, &e) {
		return exit.Usage
	}
	return exit.Code(err)
}

func (a *app) root(started *bool) *cobra.Command {
	root := &cobra.Command{
		Use:   "terraplus",
		Short: "Look up and preview Terraform resources in the terminal",
		Long: `terra+ looks up the resources of the provider version your module uses and
previews the HCL of a new resource.

Files are created only with --write, and existing ones are never changed. No command
runs a plan or applies anything. Lookups start the installed in .terraform: use it in directories you trust.`,
		Version:           version(),
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRun:  func(*cobra.Command, []string) { *started = true },
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
	}
	root.PersistentFlags().StringVar(&a.dir, "chdir", ".", "module directory")
	root.AddCommand(a.search(), a.explain(), a.add(), a.new())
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
			w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "TYPE\tKIND\tPROVIDER\tVERSION\tNOTE")
			for _, e := range hits {
				note := ""
				if e.Block.Deprecated {
					note = "deprecated"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", e.Type, e.Kind, shortSource(e.Source), e.Version, note)
			}
			return w.Flush()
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
			kind, other := schema.Managed, schema.Data
			if data {
				kind, other = other, kind
			}
			found, others := ix.Find(args[0], kind), ix.Find(args[0], other)
			if len(found) == 0 && !data {
				found, others = others, nil // the type only exists as a data source
			}
			if len(found) == 0 {
				return exit.Usagef("%s does not exist as a %s in this module's providers. Try terraplus search.", args[0], kind)
			}
			path := ""
			if len(args) == 2 {
				path = args[1]
			}
			for _, e := range found {
				if err := explain(a.out, e, path); err != nil {
					return err
				}
			}
			if len(others) > 0 && !data {
				fmt.Fprintf(a.out, "\nAlso available as a data source, to read an object that already exists:\n  terraplus explain --data %s\n", args[0])
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&data, "data", false, "explain the data source instead of the resource")
	return cmd
}

// readLine reads one answer and gives up when ctx is canceled. The pending read
// is left behind: the process is about to exit.
func readLine(ctx context.Context, in *bufio.Reader) (string, error) {
	type answer struct {
		line string
		err  error
	}
	ch := make(chan answer, 1)
	go func() {
		line, err := in.ReadString('\n')
		ch <- answer{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a := <-ch:
		return a.line, a.err
	}
}

func exactArgs(name string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return exit.Usagef("give exactly one argument: %s", name)
		}
		return nil
	}
}

func shortSource(s string) string { return strings.TrimPrefix(s, "registry.terraform.io/") }

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
