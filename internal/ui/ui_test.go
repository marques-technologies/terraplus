package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// press sends keys. A name such as "enter" is a key; other text is typed.
func press(m tea.Model, keys ...string) tea.Cmd {
	named := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "down": tea.KeyDown, "up": tea.KeyUp, "right": tea.KeyRight, "backspace": tea.KeyBackspace,
		"esc": tea.KeyEsc, "ctrl+c": tea.KeyCtrlC, "ctrl+o": tea.KeyCtrlO, "space": tea.KeySpace, "ctrl+u": tea.KeyCtrlU,
	}
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if typ, ok := named[k]; ok {
			msg = tea.KeyMsg{Type: typ}
			if k == "space" {
				msg.Runes = []rune{' '}
			}
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

func options(values ...string) []Option {
	var out []Option
	for _, v := range values {
		out = append(out, Option{Value: v})
	}
	return out
}

func TestPickerSearchKeepsSelection(t *testing.T) {
	p := newPicker("Providers", options("aws", "azure", "google", "helm", "kubernetes", "null", "random", "tls"), true, nil)
	press(p, "kube", "space", "ctrl+u", "helm", "space", "backspace")
	if !strings.Contains(p.View(), "[x] helm") || !strings.Contains(p.View(), "2 selected") {
		t.Errorf("view:\n%s", p.View())
	}
	press(p, "enter")
	if got := strings.Join(p.chosen(), ","); got != "helm,kubernetes" || !p.done {
		t.Errorf("chosen = %s", got)
	}
}

func TestPickerPutsBestMatchFirst(t *testing.T) {
	p := newPicker("One", options("k8s_api_service", "k8s_service_account", "k8s_service", "a", "b", "c", "d", "e"), false, nil)
	press(p, "service", "enter")
	if p.chosen()[0] != "k8s_service" {
		t.Errorf("chosen = %v", p.chosen())
	}
}

func TestPickerWithoutMatchesDoesNotFinish(t *testing.T) {
	p := newPicker("One", options("a", "b", "c", "d", "e", "f", "g", "h"), false, nil)
	press(p, "zzz", "down", "enter")
	if p.done || !strings.Contains(p.View(), "No matches") {
		t.Errorf("view:\n%s", p.View())
	}
	press(p, "ctrl+u", "down", "enter")
	if p.chosen()[0] != "b" {
		t.Errorf("chosen = %v", p.chosen())
	}
}

func TestPickerCheck(t *testing.T) {
	p := newPicker("Many", options("a"), true, func(s []string) error {
		if len(s) == 0 {
			return errors.New("select one")
		}
		return nil
	})
	press(p, "enter")
	if p.done || !strings.Contains(p.View(), "select one") {
		t.Errorf("view:\n%s", p.View())
	}
}

func TestForm(t *testing.T) {
	name, kind := "", ""
	f := newForm("Deployment", []Field{
		{Title: "Name", Value: &name, Doc: "The name\x1b[31m docs", Check: func(s string) error {
			if s == "" {
				return errors.New("name is required")
			}
			return nil
		}},
		{Title: "Type", Value: &kind, Options: []string{"A", "B"}},
	})
	press(f, "enter")
	if !strings.Contains(f.View(), "name is required") {
		t.Errorf("view:\n%s", f.View())
	}
	press(f, "ctrl+o")
	if v := f.View(); !strings.Contains(v, "The name") || strings.Contains(v, "\x1b[31m docs") {
		t.Errorf("docs:\n%q", v)
	}
	press(f, "x", "api", "space", "v2", "enter", "right", "up", "enter", "enter") // x only closes the docs
	if !f.done || f.answers[0] != "api v2" || f.answers[1] != "B" {
		t.Errorf("answers = %v", f.answers)
	}
}

func TestCancel(t *testing.T) {
	value := ""
	for _, m := range []tea.Model{newPicker("x", options("a"), false, nil), newForm("x", []Field{{Title: "a", Value: &value}})} {
		for _, k := range []string{"esc", "ctrl+c"} {
			cmd := press(m, k)
			if cmd == nil {
				t.Fatalf("%s did not cancel", k)
			}
			if _, ok := cmd().(tea.InterruptMsg); !ok {
				t.Errorf("%s: %T", k, cmd())
			}
		}
	}
}
