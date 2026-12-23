// Package wizard guides someone through the choices that the commands take as
// arguments. It decides which questions to ask; package ui decides how they look.
package wizard

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/marques-technologies/terraplus/internal/build"
	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/recipe"
	"github.com/marques-technologies/terraplus/internal/schema"
	"github.com/marques-technologies/terraplus/internal/text"
	"github.com/marques-technologies/terraplus/internal/ui"
)

// optionalDepth is how many levels of blocks the list of optional fields goes down.
const optionalDepth = 3

// Forms asks the questions about resources.
type Forms struct {
	UI ui.UI
	// Labels lists the resources of a type that a new one can refer to.
	Labels func(resourceType string) []string
	// Secret returns an expression for a sensitive field, so its value stays out of
	// the code. When nil, the user has to write the expression.
	Secret func(label, path, typ string) string
}

func required(title string) error { return exit.Usagef("%s is required", title) }

// Recipe asks the choices of a reviewed recipe, starting from those already made.
func (f Forms) Recipe(ctx context.Context, e schema.Entry, r recipe.Fixed) (recipe.Fixed, error) {
	var fields []ui.Field
	answers := map[string]*string{}
	for _, p := range recipe.Params(e.Type) {
		value := r.Values[p.Name]
		if value == "" {
			value = p.Default
		}
		answers[p.Name] = &value
		field := ui.Field{Title: p.Title, Example: p.Example, Value: &value, Options: p.Options}
		if p.Doc != "" {
			field.Doc = doc(e, p.Doc)
		}
		if p.Ref != "" {
			field.Options = slices.Clone(f.Labels(p.Ref))
			if value == "" && len(field.Options) > 0 {
				value = field.Options[0] // resources of one module usually go together
			}
			if !p.Required {
				field.Options = append(field.Options, "")
			}
			if len(field.Options) == 0 {
				return r, exit.Usagef("%s needs a %s, and this module has none that can be used. Add one first.", e.Type, p.Ref)
			}
			if len(field.Options) == 1 && !p.Required {
				continue // nothing to choose
			}
		}
		field.Check = func(s string) error {
			if s == "" {
				if p.Required {
					return required(p.Title)
				}
				return nil
			}
			return p.Validate(s)
		}
		fields = append(fields, field)
	}
	if err := f.UI.Fill(ctx, e.Type, fields); err != nil {
		return r, err
	}
	r.Values = map[string]string{}
	for name, v := range answers {
		if *v != "" {
			r.Values[name] = *v
		}
	}
	if e.Type == recipe.ConfigMapType && len(r.Entries) == 0 {
		if err := f.entries(ctx, &r); err != nil {
			return r, err
		}
	}
	return r, r.Validate()
}

func (f Forms) entries(ctx context.Context, r *recipe.Fixed) error {
	for {
		var answer string
		err := f.UI.Fill(ctx, fmt.Sprintf("Entry %d, without secrets", len(r.Entries)+1), []ui.Field{{
			Title: "KEY=VALUE (empty to finish)", Example: "LOG_LEVEL=info", Value: &answer,
			Check: func(s string) error {
				if s == "" {
					return nil
				}
				e, err := recipe.ParseEntry(s)
				if err == nil && slices.ContainsFunc(r.Entries, func(old recipe.Entry) bool { return old.Key == e.Key }) {
					err = exit.Usagef("entry %q was already given", e.Key)
				}
				return err
			},
		}})
		if err != nil || answer == "" {
			return err
		}
		e, err := recipe.ParseEntry(answer)
		if err != nil {
			return err
		}
		r.Entries = append(r.Entries, e)
	}
}

// Generic asks the fields of any resource: the required ones, then the optional ones
// the user picks.
func (f Forms) Generic(ctx context.Context, e schema.Entry, g recipe.Generic) (recipe.Generic, error) {
	if g.Label == "" {
		g.Label = "main"
		if err := f.UI.Fill(ctx, e.Type, []ui.Field{{
			Title: "Block label in the module", Example: "main", Value: &g.Label, Check: recipe.CheckLabel,
		}}); err != nil {
			return g, err
		}
	}
	var err error
	g.Settings, err = f.Settings(ctx, e, g.Label, g.Settings, nil)
	return g, err
}

// Settings asks the fields of a block. Suggested ones are asked together with the
// required ones, but can be left empty.
func (f Forms) Settings(ctx context.Context, e schema.Entry, label string, settings []build.Setting, suggested []string) ([]build.Setting, error) {
	var err error
	if settings, err = f.required(ctx, e, label, settings, suggested); err != nil {
		return settings, err
	}
	optional := slices.DeleteFunc(build.Optional(e.Block, optionalDepth), func(p string) bool {
		return slices.Contains(suggested, p) || slices.ContainsFunc(settings, func(s build.Setting) bool { return s.Path == p })
	})
	if len(optional) == 0 {
		return settings, nil
	}
	more, err := f.UI.Confirm(ctx, "Configure optional fields of "+e.Type+"?", "", false)
	if err != nil || !more {
		return settings, err
	}
	options := make([]ui.Option, len(optional))
	for i, p := range optional {
		options[i] = ui.Option{Value: p, Detail: build.TypeOf(build.Attribute(e.Block, p))}
	}
	picked, err := f.UI.PickMany(ctx, "Optional fields of "+e.Type, options, nil)
	if err != nil {
		return settings, err
	}
	if settings, err = f.ask(ctx, e, label, settings, picked, nil); err != nil {
		return settings, err
	}
	return f.required(ctx, e, label, settings, nil) // a block may bring its own
}

func (f Forms) required(ctx context.Context, e schema.Entry, label string, settings []build.Setting, suggested []string) ([]build.Setting, error) {
	for {
		missing, err := build.Missing(e.Block, settings)
		if err != nil || len(missing)+len(suggested) == 0 {
			return settings, err
		}
		if settings, err = f.ask(ctx, e, label, settings, missing, suggested); err != nil {
			return settings, err
		}
		suggested = nil
	}
}

func (f Forms) ask(ctx context.Context, e schema.Entry, label string, settings []build.Setting, must, may []string) ([]build.Setting, error) {
	paths := append(slices.Clone(must), may...)
	answers := make([]string, len(paths))
	var fields []ui.Field
	for i, path := range paths {
		a := build.Attribute(e.Block, path)
		if a.Sensitive && f.Secret != nil {
			settings = append(settings, build.Setting{Path: path, Value: f.Secret(label, path, build.TypeOf(a)), Expr: true})
			continue
		}
		field := ui.Field{Title: path + " (" + build.TypeOf(a) + ")", Value: &answers[i], Doc: doc(e, path) +
			"\n\nStart with = for an expression, such as =var.region or =aws_vpc.main.id. For text that starts with =, write ==."}
		if a.Sensitive {
			field.Title += ", sensitive"
			field.Example = "=var.NAME"
		}
		field.Check = func(s string) error {
			if s == "" {
				if i < len(must) {
					return required(path)
				}
				return nil
			}
			return build.Check(e.Block, setting(path, s))
		}
		fields = append(fields, field)
	}
	if len(fields) > 0 {
		if err := f.UI.Fill(ctx, e.Type, fields); err != nil {
			return settings, err
		}
	}
	for i, answer := range answers {
		if answer != "" {
			settings = append(settings, setting(paths[i], answer))
		}
	}
	return settings, nil
}

// setting reads an answer: "=x" is an expression and "==x" is the text "=x".
func setting(path, answer string) build.Setting {
	if rest, ok := strings.CutPrefix(answer, "="); ok {
		return build.Setting{Path: path, Value: rest, Expr: !strings.HasPrefix(rest, "=")}
	}
	return build.Setting{Path: path, Value: answer}
}

func doc(e schema.Entry, path string) string {
	a := build.Attribute(e.Block, path)
	if a == nil {
		return ""
	}
	return fmt.Sprintf("%s\n\nField %s, from the schema of %s %s.", text.Describe(a.Description), path, strings.TrimPrefix(e.Source, "registry.terraform.io/"), e.Version)
}
