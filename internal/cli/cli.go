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
	"github.com/marques-technologies/terraplus/internal/proposal"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type app struct {
	in          io.Reader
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
		in:          stdin,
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

No command changes the module, runs a plan or applies anything. Lookups start the
plugins installed in .terraform: use it in directories you trust.`,
		Version:           version(),
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRun:  func(*cobra.Command, []string) { *started = true },
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
	}
	root.PersistentFlags().StringVar(&a.dir, "chdir", ".", "module directory")
	root.AddCommand(a.search(), a.explain(), a.add())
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

func (a *app) add() *cobra.Command {
	var n recipe.Namespace
	var out string
	var write bool
	cmd := &cobra.Command{
		Use:     "add " + recipe.NamespaceType,
		Short:   "Preview a new resource without writing it",
		Example: "  terraplus add " + recipe.NamespaceType + " --label app --name custor-dev",
		Args:    exactArgs("TYPE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != recipe.NamespaceType {
				return exit.Usagef("there is no recipe for %s yet. Available: %s.\nTo look up its fields: terraplus explain %s", args[0], recipe.NamespaceType, args[0])
			}
			if write {
				return exit.Usagef("--write is not available yet: this version only previews. Nothing was written.")
			}
			if err := a.complete(cmd, &n); err != nil {
				return err
			}
			p, err := proposal.Namespace(cmd.Context(), a.dir, n, out, a.run)
			if err != nil {
				return err
			}
			a.preview(p, n)
			return nil
		},
	}
	cmd.Flags().StringVar(&n.Label, "label", "", "block label inside the module")
	cmd.Flags().StringVar(&n.Name, "name", "", "namespace name in the cluster")
	cmd.Flags().StringVar(&out, "out", "", "name of a new .tf file for the resource")
	cmd.Flags().BoolVar(&write, "write", false, "write the file (not available yet)")
	return cmd
}

// complete asks for missing values or, without a terminal, says which are missing.
func (a *app) complete(cmd *cobra.Command, n *recipe.Namespace) error {
	fields := []struct {
		flag, question string
		value          *string
		check          func(string) error
	}{
		{"label", "Block label in the module (e.g. app)", &n.Label, recipe.CheckLabel},
		{"name", "Namespace name in the cluster (e.g. custor-dev)", &n.Name, recipe.CheckNamespaceName},
	}
	var missing []string
	for _, f := range fields {
		if !cmd.Flags().Changed(f.flag) {
			missing = append(missing, "--"+f.flag)
		} else if err := f.check(*f.value); err != nil {
			return err
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if !a.interactive {
		return exit.Usagef("missing arguments: %s", strings.Join(missing, ", "))
	}
	in := bufio.NewReader(a.in)
	for _, f := range fields {
		for !cmd.Flags().Changed(f.flag) {
			fmt.Fprintf(a.err, "%s: ", f.question)
			line, err := readLine(cmd.Context(), in)
			if err != nil {
				fmt.Fprintln(a.err)
				return exit.Failuref("canceled. Nothing was written.")
			}
			*f.value = strings.TrimSpace(line)
			if err := f.check(*f.value); err != nil {
				fmt.Fprintln(a.err, clean(err.Error()))
				continue
			}
			break
		}
	}
	return nil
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

func (a *app) preview(p *proposal.Proposal, n recipe.Namespace) {
	w := a.out
	if p.Existing != nil {
		fmt.Fprintf(w, "%s is already declared at %s with the same content. No change needed.\n", p.Address, p.Existing)
		return
	}
	if p.Destination.Occupied {
		fmt.Fprintf(w, "%s already exists and will not be changed. Add this snippet by hand or use --out name.tf.\n\n", p.Destination.File)
	} else {
		fmt.Fprintf(w, "Preview of %s (new file, not written)\n\n", p.Destination.File)
	}
	fmt.Fprintf(w, "%s\n", p.Content)
	fmt.Fprintf(w, "%q identifies the block in the module. %q is the name in the cluster.\n", n.Label, n.Name)
	fmt.Fprintln(w, "The explicit name is terraplus's choice; the provider does not require it.")
	fmt.Fprintf(w, "Recipe tested with hashicorp/kubernetes %s.\n", p.ProviderVersion)
	if p.MissingProvider {
		fmt.Fprintln(w, "\nNote: this directory has no provider \"kubernetes\" block. Check where the cluster configuration comes from.")
	}
	fmt.Fprintln(w, "\nThis is only file text. Once it is in the module, terraform plan shows what would change in the cluster.")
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
