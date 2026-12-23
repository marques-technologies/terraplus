// Package uitest answers the questions of package ui from a script, for tests.
package uitest

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/ui"
)

// Script maps the start of a question or field title to its answer. A list of picks
// is separated by commas. Fields that are not in the script keep their initial value.
type Script map[string]string

// UI is a scripted ui.UI. It records what was asked in Log.
type UI struct {
	Script Script
	Log    io.Writer
}

func (u *UI) answer(question string) (string, bool) {
	fmt.Fprintf(u.Log, "? %s\n", question)
	best, found := "", false
	for k := range u.Script {
		if strings.HasPrefix(question, k) && (!found || len(k) > len(best)) {
			best, found = k, true
		}
	}
	return u.Script[best], found
}

func (u *UI) Pick(_ context.Context, title string, options []ui.Option) (string, error) {
	a, ok := u.answer(title)
	if !ok {
		return options[0].Value, nil
	}
	return a, known(title, options, a)
}

func known(title string, options []ui.Option, a string) error {
	if !slices.ContainsFunc(options, func(o ui.Option) bool { return o.Value == a }) {
		return fmt.Errorf("%s: %q is not an option", title, a)
	}
	return nil
}

func (u *UI) PickMany(_ context.Context, title string, options []ui.Option, check func([]string) error) ([]string, error) {
	a, _ := u.answer(title)
	var out []string
	if a != "" {
		out = strings.Split(a, ",")
	}
	for _, v := range out {
		if err := known(title, options, v); err != nil {
			return nil, err
		}
	}
	if check != nil {
		if err := check(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (u *UI) Fill(_ context.Context, title string, fields []ui.Field) error {
	for _, f := range fields {
		a, ok := u.answer(title + ": " + f.Title)
		if !ok {
			a = *f.Value
			if len(f.Options) > 0 && !slices.Contains(f.Options, a) {
				a = f.Options[0]
			}
		}
		if a == "CANCEL" {
			return exit.Failuref("canceled. Nothing was written.")
		}
		if f.Check != nil {
			if err := f.Check(a); err != nil {
				return fmt.Errorf("%s: %w", f.Title, err)
			}
		}
		*f.Value = a
	}
	return nil
}

func (u *UI) Confirm(_ context.Context, question, _ string, yes bool) (bool, error) {
	a, ok := u.answer(question)
	if !ok {
		return yes, nil
	}
	return a == "yes", nil
}
