package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/marques-technologies/terraplus/internal/build"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/module"
	"github.com/marques-technologies/terraplus/internal/proposal"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/ui"
	"github.com/marques-technologies/terraplus/internal/wizard"
	"github.com/spf13/cobra"
)

// addFlags are the arguments of add, before knowing the type.
type addFlags struct {
	params  map[string]*string // recipe choices, including label
	entries []string
	set     []string
	expr    []string
}

func (a *app) add() *cobra.Command {
	flags := addFlags{params: map[string]*string{}}
	var out string
	var create bool
	cmd := &cobra.Command{
		Use:   "add [TYPE]",
		Short: "Preview a new resource of any provider, or create its file with --write",
		Long: `Preview a new resource and the file it belongs in. With --write, create that file.

Any resource of an installed provider works. Give its fields with --set, or with
--expr for references and other expressions. In a terminal, terraplus asks for what
is missing.

These types also have a guided recipe with fewer choices:
  ` + strings.Join(recipe.Kinds(), "\n  "),
		Example: `  terraplus add
  terraplus add aws_s3_bucket --label logs --set bucket=my-logs --set tags.Team=web
  terraplus add aws_subnet --label a --expr vpc_id=aws_vpc.main.id --set cidr_block=10.0.1.0/24
  terraplus add kubernetes_deployment_v1 --label api --name api --image nginx:1.29`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || (len(args) == 0 && a.ui == nil) {
				return exit.Usagef("give exactly one argument: TYPE")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			asked := len(args) == 0
			var typ string
			var err error
			if asked {
				if typ, err = a.pickType(cmd); err != nil {
					return err
				}
			} else {
				typ = args[0]
			}
			t, err := proposal.Open(cmd.Context(), a.dir, typ, a.run)
			if err != nil {
				return err
			}
			r, filled, err := a.resource(cmd, t, flags)
			if err != nil {
				return err
			}
			p, err := t.Add(r, out)
			if err != nil {
				return err
			}
			a.preview(p, create)
			if p.Existing != nil {
				return nil
			}
			if !create && (asked || filled) && !p.Destination.Occupied {
				if create, err = a.ui.Confirm(cmd.Context(), "Create "+p.Destination.File+"?", "", true); err != nil {
					return err
				}
			}
			if !create {
				fmt.Fprintln(a.out, "\nNothing was written.")
				return nil
			}
			if err := p.Write(); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "\nCreated %s. Next: terraform validate, then terraform plan to see what would change.\n", p.Destination.File)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&flags.set, "set", nil, "FIELD=VALUE, can be repeated; see the fields with explain")
	f.StringArrayVar(&flags.expr, "expr", nil, "FIELD=EXPRESSION, such as vpc_id=aws_vpc.main.id; can be repeated")
	for _, kind := range recipe.Kinds() {
		for _, p := range recipe.Params(kind) {
			if flags.params[p.Name] != nil {
				continue
			}
			usage := "recipe: " + strings.ToLower(p.Title[:1]) + p.Title[1:]
			if p.Name == "label" {
				usage = "block label inside the module"
			}
			flags.params[p.Name] = f.String(p.Name, "", usage)
		}
	}
	f.StringArrayVar(&flags.entries, "entry", nil, "recipe: ConfigMap entry KEY=VALUE, can be repeated; no secrets")
	f.StringVar(&out, "out", "", "name of a new .tf file for the resource")
	f.BoolVar(&create, "write", false, "create the file; existing files are never changed")
	return cmd
}

func (a *app) pickType(cmd *cobra.Command) (string, error) {
	ix, err := schema.Load(cmd.Context(), a.dir, a.run)
	if err != nil {
		return "", err
	}
	var options []ui.Option
	for _, e := range ix.Resources() {
		if !e.Block.Deprecated {
			options = append(options, ui.Option{Value: e.Type, Detail: shortSource(e.Source)})
		}
	}
	if len(options) == 0 {
		return "", exit.Failuref("the providers of this module offer no resources")
	}
	return a.ui.Pick(cmd.Context(), "Select a resource", options)
}

// resource turns the flags into a recipe, asking for what is missing in a terminal.
// It reports whether it asked anything.
func (a *app) resource(cmd *cobra.Command, t *proposal.Target, flags addFlags) (recipe.Recipe, bool, error) {
	typ := t.Entry.Type
	given := map[string]string{}
	for name, v := range flags.params {
		if cmd.Flags().Changed(name) {
			given[name] = *v
		}
	}
	forms := wizard.Forms{UI: a.ui, Labels: t.Module.Labels}
	_, labeled := given["label"]
	recipeFlags := len(given) > 1 || (len(given) == 1 && !labeled) || len(flags.entries) > 0
	generic := len(flags.set)+len(flags.expr) > 0

	if t.UsesRecipe() && !generic && (recipe.Tested(t.Entry.Version) || recipeFlags || a.ui == nil) {
		r := recipe.Fixed{Kind: typ, Values: given}
		for _, s := range flags.entries {
			e, err := recipe.ParseEntry(s)
			if err != nil {
				return nil, false, err
			}
			r.Entries = append(r.Entries, e)
		}
		missing := r.MissingParams()
		if len(missing) == 0 {
			return r, false, nil
		}
		if a.ui == nil {
			return nil, false, exit.Usagef("missing arguments: --%s", strings.Join(missing, ", --"))
		}
		r, err := forms.Recipe(cmd.Context(), t.Entry, r)
		return r, true, err
	}

	if recipeFlags {
		names := make([]string, 0, len(given))
		for name := range given {
			if name != "label" {
				names = append(names, name)
			}
		}
		if len(flags.entries) > 0 {
			names = append(names, "entry")
		}
		slices.Sort(names)
		return nil, false, exit.Usagef("--%s does not apply to %s here. Give its fields with --set and --expr. To see them: terraplus explain %s",
			strings.Join(names, ", --"), typ, typ)
	}
	g := recipe.Generic{Resource: typ, Label: given["label"]}
	for _, list := range []struct {
		values []string
		expr   bool
	}{{flags.set, false}, {flags.expr, true}} {
		for _, v := range list.values {
			s, err := build.Parse(v, list.expr)
			if err != nil {
				return nil, false, err
			}
			g.Settings = append(g.Settings, s)
		}
	}
	if labeled {
		if err := recipe.CheckLabel(g.Label); err != nil {
			return nil, false, err
		}
	}
	missing, err := build.Missing(t.Entry.Block, g.Settings)
	if err != nil {
		return nil, false, err
	}
	if a.ui == nil && !labeled {
		return nil, false, exit.Usagef("missing arguments: --label")
	}
	if a.ui == nil || (labeled && len(missing) == 0) {
		return g, false, nil // HCL reports missing fields
	}
	g, err = forms.Generic(cmd.Context(), t.Entry, g)
	return g, true, err
}

func (a *app) preview(p *proposal.Proposal, create bool) {
	w := a.out
	if p.Existing != nil {
		fmt.Fprintf(w, "%s is already declared at %s with the same content. No change needed.\n", p.Address, p.Existing)
		return
	}
	switch {
	case p.Destination.Occupied:
		hint := "use --out name.tf"
		if p.Alternative != "" {
			hint = "use --out " + p.Alternative
		}
		fmt.Fprintf(w, "%s already exists and will not be changed. Add this snippet by hand or %s.\n\n", p.Destination.File, hint)
	case create:
		fmt.Fprintf(w, "Content of %s (new file)\n\n", p.Destination.File)
	default:
		fmt.Fprintf(w, "Preview of %s (new file, not written)\n\n", p.Destination.File)
	}
	fmt.Fprintf(w, "%s\n", p.Content)
	for _, s := range p.Summary {
		fmt.Fprintln(w, s)
	}
	if p.MissingProvider != "" {
		fmt.Fprintf(w, "\nNote: this directory has no provider %q block. Check where its configuration comes from.\n", p.MissingProvider)
	}
}

func shortSource(s string) string { return strings.TrimPrefix(s, module.Registry) }
