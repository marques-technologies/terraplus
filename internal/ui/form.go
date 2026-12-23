package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/marques-technologies/terraplus/internal/text"
)

// form asks one field at a time and keeps the earlier answers on screen.
type form struct {
	title   string
	fields  []Field
	answers []string
	index   int
	input   textinput.Model
	width   int
	height  int
	docs    bool
	err     error
	done    bool
}

func newForm(title string, fields []Field) *form {
	f := &form{title: title, fields: fields, answers: make([]string, len(fields)), width: 80, height: 24}
	for i, field := range fields {
		f.answers[i] = *field.Value
		if len(field.Options) > 0 && !slices.Contains(field.Options, f.answers[i]) {
			f.answers[i] = field.Options[0]
		}
	}
	f.focus(0)
	return f
}

func (f *form) focus(i int) {
	f.index, f.err = i, nil
	f.input = textinput.New()
	f.input.Prompt = ""
	if e := f.fields[i].Example; e != "" {
		f.input.Placeholder = "e.g. " + e
	}
	f.input.Width = max(10, f.width-8)
	f.input.SetValue(f.answers[i])
	f.input.Focus()
}

func (f *form) Init() tea.Cmd { return textinput.Blink }

func (f *form) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	field := f.fields[f.index]
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		f.width, f.height = msg.Width, msg.Height
		f.input.Width = max(10, f.width-8)
		return f, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return f, tea.Interrupt
		}
		if f.docs {
			f.docs = false // any key goes back to the question
			return f, nil
		}
		switch msg.String() {
		case "esc":
			return f, tea.Interrupt
		case "ctrl+o":
			f.docs = field.Doc != ""
			return f, nil
		case "shift+tab", "up":
			if f.index > 0 {
				f.focus(f.index - 1)
			}
			return f, nil
		case "enter", "tab", "down":
			answer := f.answers[f.index]
			if len(field.Options) == 0 {
				answer = strings.TrimSpace(f.input.Value())
			}
			if field.Check != nil {
				if f.err = field.Check(answer); f.err != nil {
					return f, nil
				}
			}
			f.answers[f.index] = answer
			if f.index == len(f.fields)-1 {
				f.done = true
				return f, tea.Quit
			}
			f.focus(f.index + 1)
			return f, nil
		case "left", "right", " ":
			if n := len(field.Options); n > 0 {
				by := 1
				if msg.String() == "left" {
					by = n - 1
				}
				f.answers[f.index] = field.Options[(slices.Index(field.Options, f.answers[f.index])+by)%n]
				return f, nil
			}
		}
	}
	if len(field.Options) > 0 {
		return f, nil
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return f, cmd
}

func (f *form) View() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", titleStyle.Render(f.title))
	field := f.fields[f.index]
	if f.docs {
		wrapped := lipgloss.NewStyle().Width(max(20, min(f.width-4, 100))).Render(text.Clean(field.Doc))
		lines := strings.Split(wrapped, "\n")
		lines = lines[:min(len(lines), max(3, f.height-8))]
		fmt.Fprintf(&b, "  %s\n\n  %s\n\n  %s\n", field.Title, strings.Join(lines, "\n  "), faintStyle.Render("Any key Back"))
		return b.String()
	}
	// Keep the current question on screen when there are many answers above it.
	first := 0
	if !f.done {
		first = max(0, f.index-max(1, f.height-10))
	}
	for i := first; i < f.index || (f.done && i < len(f.fields)); i++ {
		answer := f.answers[i]
		if answer == "" {
			answer = "-"
		}
		b.WriteString(ansi.Truncate(fmt.Sprintf("  %s %s", faintStyle.Render(f.fields[i].Title+":"), text.Clean(answer)), max(f.width-1, 20), "…") + "\n")
	}
	if f.done {
		return b.String() + "\n"
	}
	fmt.Fprintf(&b, "\n  %s\n", field.Title)
	help := "Enter Continue    ↑ Back    Esc Cancel"
	if len(field.Options) > 0 {
		var options []string
		for _, o := range field.Options {
			if o == "" {
				o = "(none)"
			}
			if len(options) == slices.Index(field.Options, f.answers[f.index]) {
				o = cursorStyle.Render("[" + o + "]")
			}
			options = append(options, o)
		}
		fmt.Fprintf(&b, "  %s %s\n", cursorStyle.Render("❯"), strings.Join(options, "  "))
		help = "←→ Choose    " + help
	} else {
		fmt.Fprintf(&b, "  %s %s\n", cursorStyle.Render("❯"), f.input.View())
	}
	if f.err != nil {
		fmt.Fprintf(&b, "\n  %s\n", errorStyle.Width(max(20, f.width-4)).Render(text.Clean(f.err.Error())))
	}
	if field.Doc != "" {
		help += "    Ctrl+O Field docs"
	}
	fmt.Fprintf(&b, "\n  %s\n", faintStyle.Render(help))
	return b.String()
}
