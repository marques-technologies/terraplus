package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/proposal"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/spf13/cobra"
)

func (a *app) add() *cobra.Command {
	var label, name, namespaceRef, out string
	var entries []string
	var write bool
	cmd := &cobra.Command{
		Use:   "add TYPE",
		Short: "Preview a new resource, or create its file with --write",
		Long: `Preview a new resource and the file it belongs in. With --write, create that file.

Types: ` + strings.Join(recipe.Types, ", "),
		Example: `  terraplus add kubernetes_namespace_v1 --label app --name custor-dev
  terraplus add kubernetes_config_map_v1 --label config --name app-config \
    --namespace-ref app --entry LOG_LEVEL=info --write`,
		Args: exactArgs("TYPE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			labelField := field{"label", "Block label in the module (e.g. app)", &label, recipe.CheckLabel}
			var r recipe.Recipe
			switch args[0] {
			case recipe.NamespaceType:
				for _, f := range []string{"namespace-ref", "entry"} {
					if cmd.Flags().Changed(f) {
						return exit.Usagef("--%s does not apply to %s", f, args[0])
					}
				}
				if _, err := a.ask(cmd, labelField, field{"name", "Namespace name in the cluster (e.g. custor-dev)", &name, recipe.CheckNamespaceName}); err != nil {
					return err
				}
				r = recipe.Namespace{Label: label, Name: name}
			case recipe.ConfigMapType:
				if cmd.Flags().Changed("namespace-ref") {
					if err := recipe.CheckLabel(namespaceRef); err != nil {
						return err
					}
				}
				c := recipe.ConfigMap{NamespaceRef: namespaceRef}
				for _, s := range entries {
					e, err := recipe.ParseEntry(s)
					if err != nil {
						return err
					}
					c.Entries = append(c.Entries, e)
				}
				asked, err := a.ask(cmd, labelField, field{"name", "ConfigMap name in the cluster (e.g. app-config)", &name, recipe.CheckConfigMapName})
				if err != nil {
					return err
				}
				c.Label, c.Name = label, name
				if asked {
					if err := a.askConfigMap(cmd, &c); err != nil {
						return err
					}
				}
				r = c
			default:
				return exit.Usagef("there is no recipe for %s yet. Available: %s.\nTo look up its fields: terraplus explain %s", args[0], strings.Join(recipe.Types, ", "), args[0])
			}

			p, err := proposal.New(cmd.Context(), a.dir, r, out, a.run)
			if err != nil {
				return err
			}
			a.preview(p, r, write)
			if !write || p.Existing != nil {
				return nil
			}
			if err := p.Write(); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "\nCreated %s. Next: terraform validate, then terraform plan to see what would change in the cluster.\n", p.Destination.File)
			return nil
		},
	}
	cmd.Flags().StringVar(&label, "label", "", "block label inside the module")
	cmd.Flags().StringVar(&name, "name", "", "object name in the cluster")
	cmd.Flags().StringVar(&namespaceRef, "namespace-ref", "", "label of a namespace declared in the module (ConfigMap)")
	cmd.Flags().StringArrayVar(&entries, "entry", nil, "KEY=VALUE, can be repeated; no secrets (ConfigMap)")
	cmd.Flags().StringVar(&out, "out", "", "name of a new .tf file for the resource")
	cmd.Flags().BoolVar(&write, "write", false, "create the file; existing files are never changed")
	return cmd
}

// askConfigMap offers the optional choices to someone already answering questions.
func (a *app) askConfigMap(cmd *cobra.Command, c *recipe.ConfigMap) error {
	if !cmd.Flags().Changed("namespace-ref") {
		list, err := proposal.Namespaces(a.dir)
		if err != nil {
			return err
		}
		if len(list) > 0 {
			question := fmt.Sprintf("Namespace declared in the module (%s; empty for none)", strings.Join(list, ", "))
			err := a.prompt(cmd.Context(), question, func(s string) error {
				for _, n := range append(list, "") {
					if s == n {
						c.NamespaceRef = s
						return nil
					}
				}
				return exit.Usagef("%q is not in the list", s)
			})
			if err != nil {
				return err
			}
		}
	}
	if cmd.Flags().Changed("entry") {
		return nil
	}
	for done := false; !done; {
		err := a.prompt(cmd.Context(), "Entry KEY=VALUE, no secrets (empty to finish)", func(s string) error {
			if s == "" {
				done = true
				return nil
			}
			e, err := recipe.ParseEntry(s)
			if err != nil {
				return err
			}
			for _, old := range c.Entries {
				if old.Key == e.Key {
					return exit.Usagef("entry %q was already given", e.Key)
				}
			}
			c.Entries = append(c.Entries, e)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *app) preview(p *proposal.Proposal, r recipe.Recipe, write bool) {
	w := a.out
	if p.Existing != nil {
		fmt.Fprintf(w, "%s is already declared at %s with the same content. No change needed.\n", p.Address, p.Existing)
		return
	}
	switch {
	case p.Destination.Occupied:
		fmt.Fprintf(w, "%s already exists and will not be changed. Add this snippet by hand or use --out name.tf.\n\n", p.Destination.File)
	case write:
		fmt.Fprintf(w, "Content of %s (new file)\n\n", p.Destination.File)
	default:
		fmt.Fprintf(w, "Preview of %s (new file, not written)\n\n", p.Destination.File)
	}
	fmt.Fprintf(w, "%s\n", p.Content)
	for _, s := range r.Summary() {
		fmt.Fprintln(w, s)
	}
	fmt.Fprintf(w, "Recipe tested with hashicorp/kubernetes %s.\n", p.ProviderVersion)
	if p.MissingProvider {
		fmt.Fprintln(w, "\nNote: this directory has no provider \"kubernetes\" block. Check where the cluster configuration comes from.")
	}
	if !write {
		fmt.Fprintln(w, "\nThis is only file text. Once it is in the module, terraform plan shows what would change in the cluster.")
	}
}

// field is a required argument that can also be asked for.
type field struct {
	flag, question string
	value          *string
	check          func(string) error
}

// ask validates the given values and asks for the missing ones. Without a terminal,
// it says which are missing. It reports whether any question was asked.
func (a *app) ask(cmd *cobra.Command, fields ...field) (bool, error) {
	var missing []field
	var flags []string
	for _, f := range fields {
		if !cmd.Flags().Changed(f.flag) {
			missing = append(missing, f)
			flags = append(flags, "--"+f.flag)
		} else if err := f.check(*f.value); err != nil {
			return false, err
		}
	}
	if len(missing) > 0 && !a.interactive {
		return false, exit.Usagef("missing arguments: %s", strings.Join(flags, ", "))
	}
	for _, f := range missing {
		err := a.prompt(cmd.Context(), f.question, func(s string) error {
			*f.value = s
			return f.check(s)
		})
		if err != nil {
			return true, err
		}
	}
	return len(missing) > 0, nil
}

// prompt repeats a question until accept takes the answer.
func (a *app) prompt(ctx context.Context, question string, accept func(string) error) error {
	for {
		fmt.Fprintf(a.err, "%s: ", clean(question))
		line, err := readLine(ctx, a.in)
		if err != nil {
			fmt.Fprintln(a.err)
			return exit.Failuref("canceled. Nothing was written.")
		}
		if err = accept(strings.TrimSpace(line)); err == nil {
			return nil
		}
		fmt.Fprintln(a.err, clean(err.Error()))
	}
}
