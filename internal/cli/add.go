package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terra-plus/terraplus/internal/build"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/module"
	"github.com/terra-plus/terraplus/internal/proposal"
	"github.com/terra-plus/terraplus/internal/recipe"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/ui"
	"github.com/terra-plus/terraplus/internal/wizard"
)

// addFlags are the arguments of add, before knowing the type.
type addFlags struct {
	params  map[string]*string // recipe choices, including label
	entries []string
	set     []string
	expr    []string
	count   string
	forEach string
}

func (a *app) add() *cobra.Command {
	flags := addFlags{params: map[string]*string{}}
	var out string
	var create, data bool
	cmd := &cobra.Command{
		Use:   "add [TYPE]",
		Short: "Preview a new resource or data source, or create its file with --write",
		Long: `Preview a new resource and the file it belongs in. With --write, create that file.

Any resource of an installed provider works. Give its fields with --set, or with
--expr for references and other expressions. In a terminal, terraplus asks for what
is missing.

With --count or --for-each the block has several instances, and --expr can use
count.index, each.key and each.value.

With --data, TYPE is a data source, which reads something that already exists.

These types also have a guided recipe with fewer choices:
  ` + strings.Join(recipe.Kinds(), "\n  "),
		Example: `  terraplus add
  terraplus add aws_s3_bucket --label logs --set bucket=my-logs --set tags.Team=web
  terraplus add aws_subnet --label a --expr vpc_id=aws_vpc.main.id --set cidr_block=10.0.1.0/24
  terraplus add kubernetes_deployment_v1 --label api --name api --image nginx:1.29
  terraplus add aws_subnet --label a --count 2 --expr vpc_id=aws_vpc.main.id --expr 'cidr_block="10.0.${count.index}.0/24"'
  terraplus add --data aws_vpc --label main --set tags.Name=main`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || (len(args) == 0 && a.ui == nil) {
				return exit.Usagef("give exactly one argument: TYPE")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			asked, kind := len(args) == 0, schema.Managed
			if data {
				kind = schema.Data
			}
			var typ string
			var err error
			if asked {
				if typ, err = a.pickType(cmd, kind); err != nil {
					return err
				}
			} else {
				typ = args[0]
			}
			t, err := proposal.Open(cmd.Context(), a.dir, kind, typ, (&schema.Cache{Dir: a.dir, Run: a.run}).Load)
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
			p.Print(a.out, create)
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
	f.StringVar(&flags.count, "count", "", "expression for the number of instances, such as 2")
	f.StringVar(&flags.forEach, "for-each", "", "map or set with one instance per item, such as 'toset([\"a\", \"b\"])'")
	f.StringVar(&out, "out", "", "name of a new .tf file for the block")
	f.BoolVar(&data, "data", false, "add a data source instead of a resource")
	f.BoolVar(&create, "write", false, "create the file; existing files are never changed")
	return cmd
}

func (a *app) pickType(cmd *cobra.Command, kind schema.Kind) (string, error) {
	ix, err := schema.Load(cmd.Context(), a.dir, a.run)
	if err != nil {
		return "", err
	}
	var options []ui.Option
	for _, e := range ix.Types(kind) {
		if !e.Block.Deprecated {
			options = append(options, ui.Option{Value: e.Type, Detail: module.ShortSource(e.Source)})
		}
	}
	if len(options) == 0 {
		return "", exit.Failuref("the providers of this module offer no %ss", kind)
	}
	return a.ui.Pick(cmd.Context(), "Select a "+kind.String(), options)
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
	generic := len(flags.set)+len(flags.expr) > 0 || cmd.Flags().Changed("count") || cmd.Flags().Changed("for-each")
	for _, name := range []string{"count", "for-each"} {
		if v, _ := cmd.Flags().GetString(name); cmd.Flags().Changed(name) && strings.TrimSpace(v) == "" {
			return nil, false, exit.Usagef("--%s is empty", name)
		}
	}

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
		explain := typ
		if t.Entry.Kind == schema.Data {
			explain = "--data " + typ
		}
		return nil, false, exit.Usagef("--%s does not apply to %s here. Give its fields with --set and --expr. To see them: terraplus explain %s",
			strings.Join(names, ", --"), typ, explain)
	}
	settings, err := build.ParseAll(flags.set, flags.expr)
	if err != nil {
		return nil, false, err
	}
	g := recipe.Generic{Resource: typ, Label: given["label"], Settings: settings, Count: flags.count, ForEach: flags.forEach}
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
