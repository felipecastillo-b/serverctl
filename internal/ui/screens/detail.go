package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Detail is a static screen pushed on top of the active module. The shell
// owns the navigation stack; a detail renders the title and lines it was
// handed, wraps them to the pane width and scrolls a window taller than the
// pane with the same keys and wheel step as the table screens.
type Detail struct {
	title string
	lines []string

	// wrapped caches lines wrapped to lastWidth for the current width.
	// height is the body height of the last render (the status row is not
	// part of it); both drive page sizes, mouse bounds and clamping.
	wrapped   []string
	lastWidth int
	height    int
	offset    int
}

// NewDetail builds a static detail screen from the title shown in the
// header and the plain-text body lines.
func NewDetail(title string, lines []string) *Detail {
	return &Detail{title: title, lines: lines, lastWidth: -1}
}

// Init returns no command: details render data handed in at construction.
func (d *Detail) Init() tea.Cmd { return nil }

// Update ignores every message: a detail holds no state of its own.
func (d *Detail) Update(tea.Msg) (Screen, tea.Cmd) { return d, nil }

// UpdateKey handles the built-in scroll keys and leaves every other key to
// the shell: esc still pops the detail, q quits, ? opens help and tab cycles
// modules (ARCHITECTURE.md §6 shadowing is per-key, not wholesale).
func (d *Detail) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	switch msg.String() {
	case "up":
		d.move(-1)
	case "down":
		d.move(1)
	case "pgup":
		d.move(-d.page())
	case "pgdown":
		d.move(d.page())
	case "ctrl+u":
		d.move(-d.halfPage())
	case "ctrl+d":
		d.move(d.halfPage())
	case "home":
		d.offset = 0
		d.clampOffset()
	case "end":
		d.offset = len(d.wrapped)
		d.clampOffset()
	default:
		return d, nil, false
	}
	return d, nil, true
}

// UpdateMouse scrolls one row per wheel notch inside the detail pane. Events
// over the sidebar (negative coordinates), past the pane edge or over the
// overflow status row fall through to the shell.
func (d *Detail) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	if d.lastWidth <= 0 || d.height <= 0 {
		return d, nil, false
	}
	if msg.X < 0 || msg.Y < 0 || msg.X >= d.lastWidth || msg.Y >= d.height {
		return d, nil, false
	}
	if msg.Action != tea.MouseActionPress {
		return d, nil, false
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		d.move(-1)
		return d, nil, true
	case tea.MouseButtonWheelDown:
		d.move(1)
		return d, nil, true
	}
	return d, nil, false
}

// move shifts the window by delta rows and clamps it to the content.
func (d *Detail) move(delta int) {
	if delta == 0 {
		return
	}
	d.offset += delta
	d.clampOffset()
}

// page is one viewport page of rows.
func (d *Detail) page() int {
	if d.height > 0 {
		return d.height
	}
	return 1
}

// halfPage is half a viewport page, floored at one row.
func (d *Detail) halfPage() int {
	return max(1, d.page()/2)
}

// clampOffset keeps the window inside the wrapped content.
func (d *Detail) clampOffset() {
	maxOffset := len(d.wrapped) - d.height
	if maxOffset < 0 {
		maxOffset = 0
	}
	if d.offset > maxOffset {
		d.offset = maxOffset
	}
	if d.offset < 0 {
		d.offset = 0
	}
}

// View renders the wrapped body window. Content that fits renders every line
// as before; a pane shorter than the content trades its last row for a plain
// status line naming the visible window. A single-row pane keeps the content
// row and drops the status line: the window is always at least one row.
func (d *Detail) View(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	if width != d.lastWidth {
		d.wrapped = nil
		for _, line := range d.lines {
			d.wrapped = append(d.wrapped, wrapDetailLine(line, width)...)
		}
		d.lastWidth = width
	}
	if len(d.wrapped) == 0 {
		d.height = height
		d.offset = 0
		return ""
	}

	overflow := len(d.wrapped) > height
	body := height
	showStatus := overflow && height > 1
	if showStatus {
		body = height - 1
	}
	d.height = body
	d.clampOffset()
	end := min(d.offset+body, len(d.wrapped))

	out := make([]string, 0, body+1)
	out = append(out, d.wrapped[d.offset:end]...)
	if showStatus {
		status := fmt.Sprintf("lines %d-%d of %d · ↑/↓ scroll", d.offset+1, end, len(d.wrapped))
		out = append(out, ansi.Truncate(status, width, "…"))
	}
	return strings.Join(out, "\n")
}

// Title returns the detail title shown in the header.
func (d *Detail) Title() string { return d.title }

// Hints lists the built-in scroll bindings for the help overlay; esc stays
// the shell's back key and is documented by the global section.
func (d *Detail) Hints() []key.Binding {
	return []key.Binding{
		key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "scroll")),
		key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "page")),
		key.NewBinding(key.WithKeys("ctrl+u", "ctrl+d"), key.WithHelp("ctrl+u/d", "half page")),
		key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home/end", "first/last")),
	}
}

// detailLabelWidth is the width of the widest colonized field label; the
// value column starts two spaces after it.
func detailLabelWidth(fields [][2]string) int {
	widest := 0
	for _, field := range fields {
		if n := len(field[0]) + 1; n > widest {
			widest = n
		}
	}
	return widest
}

// renderDetailFields renders label/value pairs as aligned lines, one per
// field, with the colonized labels padded to the widest one so every value
// starts in the same column.
func renderDetailFields(fields [][2]string) []string {
	widest := detailLabelWidth(fields)
	lines := make([]string, len(fields))
	for i, field := range fields {
		label := field[0] + ":"
		lines[i] = fmt.Sprintf("%-*s  %s", widest, label, field[1])
	}
	return lines
}

// wrapDetailLine wraps line into chunks of at most width terminal cells.
// Tabs expand to four spaces and an empty line yields one empty chunk. A
// chunk breaks at its last space when one came before the overflow — the
// space itself is dropped — and hard-breaks otherwise. Runes are never
// split; display width is measured with lipgloss.Width so a wide rune
// counts as the cells it occupies. A single rune wider than width is the
// only chunk that may exceed the bound.
func wrapDetailLine(line string, width int) []string {
	if width <= 0 {
		return nil
	}
	line = strings.ReplaceAll(line, "\t", "    ")
	if line == "" {
		return []string{""}
	}

	runes := []rune(line)
	out := make([]string, 0, len(runes)/width+1)
	start := 0
	for start < len(runes) {
		end, used, lastSpace := start, 0, -1
		for end < len(runes) {
			w := lipgloss.Width(string(runes[end]))
			if used+w > width {
				break
			}
			if runes[end] == ' ' {
				lastSpace = end
			}
			used += w
			end++
		}
		if end < len(runes) && lastSpace > start {
			out = append(out, string(runes[start:lastSpace]))
			start = lastSpace + 1
			continue
		}
		if end == start {
			// A rune wider than the bound: keep it alone.
			end++
		}
		out = append(out, string(runes[start:end]))
		start = end
	}
	return out
}
