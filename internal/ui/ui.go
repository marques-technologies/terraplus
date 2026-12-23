// Package ui asks questions in a terminal.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/marques-technologies/terraplus/internal/exit"
)

// Option is an item of a list.
type Option struct {
	Value  string
	Detail string // shown after the value
}

// Field is a question of a form.
type Field struct {
	Title   string
	Example string
	Value   *string // initial value and answer
	Options []string
	Check   func(string) error // called with every answer, including an empty one
	Doc     string             // shown on request
}

// UI asks questions. Every method fails when the user cancels.
type UI interface {
	// Pick chooses one option.
	Pick(ctx context.Context, title string, options []Option) (string, error)
	// PickMany chooses any number of options, in the order of the list.
	PickMany(ctx context.Context, title string, options []Option, check func([]string) error) ([]string, error)
	// Fill asks every field.
	Fill(ctx context.Context, title string, fields []Field) error
	Confirm(ctx context.Context, question, detail string, yes bool) (bool, error)
}

// Terminal is the UI for people.
type Terminal struct {
	In  *os.File
	Out io.Writer
}

func (t Terminal) run(ctx context.Context, m tea.Model) (tea.Model, error) {
	out, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(t.In), tea.WithOutput(t.Out)).Run()
	if ctx.Err() != nil || errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) {
		return nil, exit.Failuref("canceled. Nothing was written.")
	}
	if err != nil {
		return nil, exit.Failuref("the terminal interface failed: %v", err)
	}
	return out, nil
}

func (t Terminal) Pick(ctx context.Context, title string, options []Option) (string, error) {
	m, err := t.run(ctx, newPicker(title, options, false, nil))
	if err != nil {
		return "", err
	}
	return m.(*picker).chosen()[0], nil
}

func (t Terminal) PickMany(ctx context.Context, title string, options []Option, check func([]string) error) ([]string, error) {
	m, err := t.run(ctx, newPicker(title, options, true, check))
	if err != nil {
		return nil, err
	}
	return m.(*picker).chosen(), nil
}

func (t Terminal) Fill(ctx context.Context, title string, fields []Field) error {
	m, err := t.run(ctx, newForm(title, fields))
	if err != nil {
		return err
	}
	for i, v := range m.(*form).answers {
		*fields[i].Value = v
	}
	return nil
}

func (t Terminal) Confirm(ctx context.Context, question, detail string, yes bool) (bool, error) {
	if detail != "" {
		fmt.Fprintf(t.Out, "%s\n\n", detail)
	}
	options := []Option{{Value: "No"}, {Value: "Yes"}}
	if yes {
		options = []Option{{Value: "Yes"}, {Value: "No"}}
	}
	answer, err := t.Pick(ctx, question, options)
	return answer == "Yes", err
}
