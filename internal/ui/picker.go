package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/marques-technologies/terraplus/internal/text"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "25", Dark: "39"})
	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "25", Dark: "39"})
	faintStyle  = lipgloss.NewStyle().Faint(true)
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "160", Dark: "203"})
)

// searchFrom is the list size from which a search line appears.
const searchFrom = 8

// picker is a list with search. Typing filters, space selects and enter continues.
type picker struct {
	title    string
	options  []Option
	many     bool
	check    func([]string) error
	selected map[int]bool
	visible  []int // indexes of options that match the search
	search   string
	cursor   int // position in visible
	offset   int
	width    int
	rows     int
	err      error
	done     bool
}

func newPicker(title string, options []Option, many bool, check func([]string) error) *picker {
	p := &picker{title: title, options: options, many: many, check: check, selected: map[int]bool{}, width: 80, rows: 10}
	p.filter()
	return p
}

func (p *picker) chosen() []string {
	if !p.many {
		return []string{p.options[p.visible[p.cursor]].Value}
	}
	var out []string
	for i, o := range p.options {
		if p.selected[i] {
			out = append(out, o.Value)
		}
	}
	return out
}

func (p *picker) searchable() bool { return len(p.options) >= searchFrom }

// filter keeps the options that contain every term, best matches first.
func (p *picker) filter() {
	p.visible, p.cursor, p.offset = nil, 0, 0
	search := strings.ToLower(strings.TrimSpace(p.search))
	ranks := map[int]int{}
	for i, o := range p.options {
		value := strings.ToLower(o.Value)
		if !slices.ContainsFunc(strings.Fields(search), func(t string) bool { return !strings.Contains(value, t) }) {
			p.visible = append(p.visible, i)
			ranks[i] = rank(value, search)
		}
	}
	slices.SortStableFunc(p.visible, func(a, b int) int { return ranks[a] - ranks[b] })
}

// rank puts exact matches first, then prefixes. The first part of a name, such as
// "kubernetes_" or "hashicorp/", is optional.
func rank(value, search string) int {
	short := value
	if i := strings.IndexAny(value, "_/"); i >= 0 {
		short = value[i+1:]
	}
	switch {
	case value == search:
		return 0
	case short == search:
		return 1
	case strings.HasPrefix(value, search) || strings.HasPrefix(short, search):
		return 2
	}
	return 3
}

func (p *picker) move(by int) {
	p.cursor = max(0, min(p.cursor+by, len(p.visible)-1))
	p.offset = max(p.cursor-p.rows+1, min(p.offset, p.cursor))
}

func (p *picker) Init() tea.Cmd { return nil }

func (p *picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.rows = msg.Width, max(3, min(12, msg.Height-8))
		p.move(0)
	case tea.KeyMsg:
		p.err = nil
		switch msg.String() {
		case "ctrl+c", "esc":
			return p, tea.Interrupt
		case "up":
			p.move(-1)
		case "down":
			p.move(1)
		case "pgup":
			p.move(-p.rows)
		case "pgdown":
			p.move(p.rows)
		case "backspace":
			if p.search != "" {
				r := []rune(p.search)
				p.search = string(r[:len(r)-1])
				p.filter()
			}
		case "ctrl+u":
			p.search = ""
			p.filter()
		case "enter":
			if !p.many && len(p.visible) == 0 {
				return p, nil
			}
			if p.many && p.check != nil {
				if p.err = p.check(p.chosen()); p.err != nil {
					return p, nil
				}
			}
			p.done = true
			return p, tea.Quit
		case " ":
			if p.many && len(p.visible) > 0 {
				i := p.visible[p.cursor]
				p.selected[i] = !p.selected[i]
			}
		default:
			if msg.Type == tea.KeyRunes && p.searchable() {
				p.search += text.Clean(strings.ReplaceAll(string(msg.Runes), "\n", ""))
				p.filter()
			}
		}
	}
	return p, nil
}

func (p *picker) View() string {
	if p.done {
		answer := strings.Join(p.chosen(), ", ")
		if answer == "" {
			answer = "none"
		}
		return fmt.Sprintf("%s %s\n", titleStyle.Render(p.title), answer)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", titleStyle.Render(p.title))
	if p.searchable() {
		fmt.Fprintf(&b, "  Search: %s█\n\n", p.search)
	}
	if len(p.visible) == 0 {
		b.WriteString("  No matches\n")
	}
	for row := p.offset; row < min(p.offset+p.rows, len(p.visible)); row++ {
		i := p.visible[row]
		mark := ""
		if p.many {
			mark = "[ ] "
			if p.selected[i] {
				mark = "[x] "
			}
		}
		line := mark + text.Clean(p.options[i].Value)
		if d := p.options[i].Detail; d != "" {
			line += "  " + faintStyle.Render(text.Clean(d))
		}
		if row == p.cursor {
			line = cursorStyle.Render("❯ ") + line
		} else {
			line = "  " + line
		}
		b.WriteString(ansi.Truncate("  "+line, p.width-1, "…") + "\n")
	}
	var status []string
	if len(p.visible) > p.rows {
		status = append(status, fmt.Sprintf("%d of %d", p.cursor+1, len(p.visible)))
	}
	if p.many {
		n := 0
		for _, on := range p.selected {
			if on {
				n++
			}
		}
		status = append(status, fmt.Sprintf("%d selected", n))
	}
	if len(status) > 0 {
		fmt.Fprintf(&b, "\n    %s\n", faintStyle.Render(strings.Join(status, ", ")))
	}
	if p.err != nil {
		fmt.Fprintf(&b, "\n  %s\n", errorStyle.Render(text.Clean(p.err.Error())))
	}
	help := "↑↓ Navigate   "
	if p.searchable() {
		help = "Type to search   " + help
	}
	if p.many {
		help += "Space Select   "
	}
	help += "Enter Continue   Esc Cancel"
	fmt.Fprintf(&b, "\n  %s\n", faintStyle.Render(ansi.Truncate(help, max(p.width-3, 10), "…")))
	return b.String()
}
