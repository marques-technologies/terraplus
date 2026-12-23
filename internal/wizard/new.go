package wizard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/terra-plus/terraplus/internal/build"
	"github.com/terra-plus/terraplus/internal/exit"
	"github.com/terra-plus/terraplus/internal/module"
	"github.com/terra-plus/terraplus/internal/recipe"
	"github.com/terra-plus/terraplus/internal/registry"
	"github.com/terra-plus/terraplus/internal/scaffold"
	"github.com/terra-plus/terraplus/internal/schema"
	"github.com/terra-plus/terraplus/internal/text"
	"github.com/terra-plus/terraplus/internal/ui"
	"github.com/terra-plus/terraplus/internal/write"
	"github.com/zclconf/go-cty/cty"
)

// Registry is what the wizard needs from the Terraform Registry.
type Registry interface {
	Providers(context.Context) ([]registry.Provider, error)
	Versions(ctx context.Context, source string) ([]string, error)
}

// New guides the creation of a module.
type New struct {
	UI       ui.UI
	Out      io.Writer
	Registry Registry
	// Terraform operations, all run in a temporary directory.
	Available func() error
	Install   func(ctx context.Context, dir string) error
	Validate  func(ctx context.Context, dir string) error
	Schema    schema.Runner
}

const (
	otherProvider = "Other provider"
	otherVersion  = "Other version"
	lockFile      = ".terraform.lock.hcl"
)

// suggested are optional provider fields that most modules set. This is editorial:
// everything else stays reachable in the list of optional fields.
var suggested = map[string][]string{
	"hashicorp/kubernetes":  {"config_path", "config_context"},
	"hashicorp/aws":         {"region"},
	"hashicorp/google":      {"project", "region"},
	"hashicorp/google-beta": {"project", "region"},
	"hashicorp/azurerm":     {"subscription_id"},
}

// Run asks everything and creates the module in dir. Nothing is written there before
// the user confirms the final files.
func (n New) Run(ctx context.Context, dir string, providers []scaffold.Provider) error {
	if err := scaffold.CheckDestination(dir); err != nil {
		return err
	}
	parent := filepath.Dir(filepath.Clean(dir))
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		return exit.Failuref("%s does not exist. Create it first.", parent)
	}
	providers, err := n.providers(ctx, providers)
	if err != nil {
		return err
	}
	if err := n.Available(); err != nil {
		fmt.Fprintf(n.Out, "%s\nWithout Terraform, only the provider files can be created.\n\n", err)
		return n.finish(ctx, dir, "", providers, nil)
	}
	install, err := n.UI.Confirm(ctx, "Download the providers now?",
		"They are needed to show the documentation, generate resources and validate the result.\nSome are small and some, such as hashicorp/aws, take hundreds of MB. This runs terraform init in a temporary directory.", true)
	if err != nil {
		return err
	}
	if !install {
		return n.finish(ctx, dir, "", providers, nil)
	}

	// Next to the destination, so the installed plugins can be moved there at the end.
	staging, err := os.MkdirTemp(parent, ".terraplus-")
	if err != nil {
		return exit.Failuref("could not create a temporary directory: %v", err)
	}
	defer os.RemoveAll(staging)
	if err := write.Create(staging, []write.File{scaffold.Requirements(providers)}); err != nil {
		return err
	}
	fmt.Fprintln(n.Out, "Downloading providers...")
	if err := n.Install(ctx, staging); err != nil {
		return err
	}
	n.step("Providers installed")
	ix, err := schema.Load(ctx, staging, n.Schema)
	if err != nil {
		return err
	}
	n.step("Schema loaded")

	d := &draft{labels: map[string][]string{}, variables: map[string]string{}}
	forms := Forms{UI: n.UI, Labels: func(t string) []string { return d.labels[t] }, Secret: d.secret}
	for i := range providers {
		p := &providers[i]
		source := module.NormalizeSource(p.Source)
		p.Schema = ix.Provider(source)
		var known []string
		for _, path := range suggested[strings.ToLower(p.Source)] {
			given := slices.ContainsFunc(p.Settings, func(s build.Setting) bool { return s.Path == path })
			if !given && build.Attribute(p.Schema, path) != nil {
				known = append(known, path)
			}
		}
		e := schema.Entry{Type: "provider " + p.Name(), Source: source, Version: p.Version, Block: p.Schema}
		if p.Settings, err = forms.Settings(ctx, e, p.Name(), p.Settings, known); err != nil {
			return err
		}
	}
	if err := n.resources(ctx, ix, forms, d); err != nil {
		return err
	}
	return n.finish(ctx, dir, staging, providers, d)
}

func (n New) step(s string) { fmt.Fprintf(n.Out, "✓ %s\n", s) }

func (n New) providers(ctx context.Context, given []scaffold.Provider) ([]scaffold.Provider, error) {
	if len(given) == 0 {
		sources, err := n.sources(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range sources {
			given = append(given, scaffold.Provider{Source: s})
		}
	}
	for i := range given {
		if given[i].Version != "" {
			continue
		}
		v, err := n.version(ctx, given[i].Source)
		if err != nil {
			return nil, err
		}
		given[i].Version = v
	}
	return given, nil
}

func (n New) sources(ctx context.Context) ([]string, error) {
	list, err := n.Registry.Providers(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, exit.Failuref("canceled. Nothing was written.")
		}
		fmt.Fprintf(n.Out, "%s\nType the provider instead.\n\n", text.Clean(err.Error()))
	}
	var picked []string
	if len(list) > 0 {
		options := []ui.Option{{Value: otherProvider, Detail: "type namespace/name, for community providers"}}
		for _, p := range list {
			options = append(options, ui.Option{Value: p.Source, Detail: p.Tier})
		}
		picked, err = n.UI.PickMany(ctx, "Select your providers", options, func(s []string) error {
			if len(s) == 0 {
				return exit.Usagef("select at least one provider with space")
			}
			return scaffold.CheckProviders(slices.DeleteFunc(slices.Clone(s), func(p string) bool { return p == otherProvider }))
		})
		if err != nil || picked[0] != otherProvider {
			return picked, err
		}
		picked = picked[1:]
	}
	var other string
	err = n.UI.Fill(ctx, otherProvider, []ui.Field{{
		Title: "Provider", Example: "namespace/name", Value: &other,
		Check: func(s string) error {
			return errors.Join(registry.CheckSource(s), scaffold.CheckProviders(append(slices.Clone(picked), s)))
		},
	}})
	return append(picked, other), err
}

func (n New) version(ctx context.Context, source string) (string, error) {
	versions, err := n.Registry.Versions(ctx, source)
	if err != nil {
		if exit.Code(err) == exit.Usage || ctx.Err() != nil {
			return "", err
		}
		fmt.Fprintf(n.Out, "%s\nType the version instead.\n\n", text.Clean(err.Error()))
	}
	if len(versions) > 0 {
		var options []ui.Option
		for i, v := range versions {
			detail := ""
			if i == 0 {
				detail = "latest"
			}
			if strings.EqualFold(source, scaffold.Kubernetes) && recipe.Tested(v) {
				detail = strings.TrimPrefix(detail+", tested with the recipes", ", ")
			}
			options = append(options, ui.Option{Value: v, Detail: detail})
		}
		v, err := n.UI.Pick(ctx, "Version of "+source, append(options, ui.Option{Value: otherVersion}))
		if err != nil || v != otherVersion {
			return v, err
		}
	}
	var v string
	err = n.UI.Fill(ctx, source, []ui.Field{{Title: "Exact version", Example: "1.2.3", Value: &v, Check: scaffold.CheckVersion}})
	return v, err
}

// draft collects the resources and variables of the new module.
type draft struct {
	files     []write.File
	labels    map[string][]string
	variables map[string]string // name to type
	notes     []string          // about the resources, shown with the files
}

var notIdentifier = regexp.MustCompile(`[^A-Za-z0-9_]+`)

// secret declares a sensitive variable and returns the reference to it.
func (d *draft) secret(label, path, typ string) string {
	if strings.HasPrefix(typ, "nested") {
		typ = "any"
	}
	base := notIdentifier.ReplaceAllString(label+"_"+path, "_")
	name := base
	for i := 2; d.variables[name] != ""; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	d.variables[name] = typ
	return "var." + name
}

func (d *draft) add(name string, block []byte) {
	for i := range d.files {
		if d.files[i].Name == name {
			d.files[i].Content = append(append(d.files[i].Content, '\n'), block...)
			return
		}
	}
	d.files = append(d.files, write.File{Name: name, Content: block})
}

func (d *draft) variablesFile() (write.File, error) {
	f := hclwrite.NewEmptyFile()
	names := make([]string, 0, len(d.variables))
	for name := range d.variables {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		if i > 0 {
			f.Body().AppendNewline()
		}
		b := f.Body().AppendNewBlock("variable", []string{name}).Body()
		typ, diags := hclsyntax.ParseExpression([]byte(d.variables[name]), "", hclStart)
		if diags.HasErrors() || typ == nil {
			return write.File{}, exit.Failuref("could not declare the variable %s", name)
		}
		b.SetAttributeRaw("type", rawTokens(d.variables[name]))
		b.SetAttributeValue("sensitive", cty.True)
	}
	return write.File{Name: "variables.tf", Content: hclwrite.Format(f.Bytes())}, nil
}

func (n New) resources(ctx context.Context, ix *schema.Index, forms Forms, d *draft) error {
	entries := map[string]schema.Entry{}
	var options []ui.Option
	for _, e := range ix.Resources() {
		if e.Block.Deprecated || entries[e.Type].Type != "" {
			continue
		}
		entries[e.Type] = e
		detail := strings.TrimPrefix(e.Source, module.Registry)
		if hasRecipe(e) {
			detail += ", guided"
		}
		options = append(options, ui.Option{Value: e.Type, Detail: detail})
	}
	picked, err := n.UI.PickMany(ctx, "Select resources", options, nil)
	if err != nil {
		return err
	}
	// Recipes go in the order they refer to each other.
	slices.SortStableFunc(picked, func(a, b string) int { return order(a) - order(b) })
	for _, typ := range picked {
		e := entries[typ]
		var r recipe.Recipe
		if hasRecipe(e) {
			if typ == recipe.ServiceType && len(d.labels[recipe.DeploymentType]) == 0 {
				fmt.Fprintf(n.Out, "Skipped %s: the recipe needs a Deployment, and none was selected.\n", typ)
				continue
			}
			r, err = forms.Recipe(ctx, e, recipe.Fixed{Kind: typ})
		} else {
			r, err = forms.Generic(ctx, e, recipe.Generic{Resource: typ})
		}
		if err != nil {
			return err
		}
		block, err := r.HCL(e.Version, e.Block)
		if err != nil {
			return err
		}
		d.add(r.File(), block)
		if g, ok := r.(recipe.Generic); ok {
			if note := build.NullNote(e.Block, g.Settings); note != "" {
				d.notes = append(d.notes, typ+"."+g.Label+": "+note)
			}
		}
		d.labels[typ] = append(d.labels[typ], r.BlockLabel())
	}
	return nil
}

func hasRecipe(e schema.Entry) bool {
	return e.Source == module.KubernetesSource && recipe.Has(e.Type) && recipe.Tested(e.Version)
}

func order(typ string) int {
	if i := slices.Index(recipe.Kinds(), typ); i >= 0 {
		return i
	}
	return len(recipe.Kinds())
}

// finish shows the files, validates them when the providers are installed in staging,
// and creates the module after a confirmation.
func (n New) finish(ctx context.Context, dir, staging string, providers []scaffold.Provider, d *draft) error {
	if staging == "" {
		if err := n.withoutSchema(ctx, providers); err != nil {
			return err
		}
	}
	files, err := scaffold.Files(providers)
	if err != nil {
		return err
	}
	if d != nil {
		files = append(files, d.files...)
		if len(d.variables) > 0 {
			f, err := d.variablesFile()
			if err != nil {
				return err
			}
			files = append(files, f)
		}
	}
	n.step("Configuration generated")
	question, yes := fmt.Sprintf("Create %d files in %s?", len(files), dir), true
	if staging != "" {
		if err := write.Create(staging, files[1:]); err != nil { // terraform.tf is there
			return err
		}
		if err := n.Validate(ctx, staging); err != nil {
			if ctx.Err() != nil {
				return err
			}
			fmt.Fprintf(n.Out, "✗ %s\n\n", text.Clean(err.Error()))
			question, yes = "The configuration is not valid yet. Create the files anyway, to fix them by hand?", false
		} else {
			n.step("Terraform validation passed")
		}
	}
	fmt.Fprintln(n.Out)
	for _, f := range files {
		if f.Name != ".gitignore" {
			fmt.Fprintf(n.Out, "--- %s\n\n%s\n", f.Name, f.Content)
		}
	}
	for _, p := range providers {
		if note := build.NullNote(p.Schema, p.Settings); p.Schema != nil && note != "" {
			fmt.Fprintf(n.Out, "provider %q: %s\n", p.Name(), note)
		}
	}
	if d != nil {
		for _, note := range d.notes {
			fmt.Fprintln(n.Out, note)
		}
	}
	ok, err := n.UI.Confirm(ctx, question, "", yes)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(n.Out, "Nothing was written.")
		return nil
	}
	if staging != "" {
		lock, err := os.ReadFile(filepath.Join(staging, lockFile))
		if err != nil {
			return exit.Failuref("could not read the lock file: %v", err)
		}
		files = append(files, write.File{Name: lockFile, Content: lock})
	}
	if err := scaffold.Write(dir, files); err != nil {
		return err
	}
	fmt.Fprintf(n.Out, "\nGenerated files in %s\n\n", dir)
	for _, f := range files {
		fmt.Fprintf(n.Out, "  + %s\n", f.Name)
	}
	next := "terraform init"
	if staging != "" && os.Rename(filepath.Join(staging, ".terraform"), filepath.Join(dir, ".terraform")) == nil {
		next = "terraform plan"
	}
	fmt.Fprintf(n.Out, "\nNext: cd %s && %s\n", dir, next)
	if d != nil && len(d.variables) > 0 {
		fmt.Fprintln(n.Out, "Sensitive values are variables. Give them in TF_VAR_name or in a .tfvars file, which .gitignore leaves out of Git.")
	}
	return nil
}

// withoutSchema asks the little that is known about a provider without its schema.
func (n New) withoutSchema(ctx context.Context, providers []scaffold.Provider) error {
	for i := range providers {
		p := &providers[i]
		if !strings.EqualFold(p.Source, scaffold.Kubernetes) || len(p.Settings) > 0 {
			continue
		}
		path, kubeContext := "~/.kube/config", ""
		if err := n.UI.Fill(ctx, p.Source, []ui.Field{
			{Title: "Kubeconfig path", Value: &path, Check: CheckText("kubeconfig path")},
			{Title: "Kubeconfig context", Example: "kind-dev", Value: &kubeContext, Check: CheckText("context")},
		}); err != nil {
			return err
		}
		p.Settings = []build.Setting{{Path: "config_path", Value: path}, {Path: "config_context", Value: kubeContext}}
	}
	return nil
}
