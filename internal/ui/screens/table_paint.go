package screens

import (
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// paintLastColumn colorizes the values of a rendered table's last
// column, line by line. Table cells must reach the widget as PLAIN
// text: bubbles/table v1.0.0 truncates every cell with
// runewidth.Truncate, which counts escape runes as display width, so a
// pre-styled value is cut mid-sequence and the unterminated CSI
// corrupts the rendered line (the storage USE% cells and the Users
// RESULT verdicts are the two callers). Painting after the widget
// renders keeps the pane geometry intact.
//
// The column start is derived from the column widths, the cell's plain
// value is read back from the rendered line, and only the value glyphs
// get a foreground color. colorFor maps that trimmed plain text to the
// color to paint it with; cells it rejects pass through untouched. The
// value is closed with a foreground-only reset (SGR 39), so the
// selected row's background survives. In a no-color profile lipgloss
// emits no escape and the plain text passes through unchanged.
func paintLastColumn(rendered string, cols []table.Column, colorFor func(string) (lipgloss.Color, bool)) string {
	if len(cols) == 0 {
		return rendered
	}
	start := 0
	for _, col := range cols[:len(cols)-1] {
		start += col.Width + 1 // one-cell right gutter per Cell style
	}
	cellWidth := cols[len(cols)-1].Width
	lines := strings.Split(rendered, "\n")
	for i := 1; i < len(lines); i++ { // line 0 is the header
		span := ansi.Cut(lines[i], start, start+cellWidth)
		label := strings.TrimSpace(ansi.Strip(span))
		color, ok := colorFor(label)
		if !ok {
			continue
		}
		prefix, ok := foregroundSGR(color)
		if !ok {
			continue
		}
		painted := strings.Replace(span, label, prefix+label+"\x1b[39m", 1)
		lines[i] = ansi.Cut(lines[i], 0, start) + painted +
			ansi.Cut(lines[i], start+cellWidth, lipgloss.Width(lines[i]))
	}
	return strings.Join(lines, "\n")
}

// foregroundSGR extracts the opening SGR sequence lipgloss emits for a
// foreground color, without its trailing reset, so a value can be
// painted inside an already-styled line. It reports false in a no-color
// profile, where painting is unnecessary.
func foregroundSGR(color lipgloss.Color) (string, bool) {
	const probe = "x"
	rendered := lipgloss.NewStyle().Foreground(color).Render(probe)
	i := strings.Index(rendered, probe)
	if i <= 0 {
		return "", false
	}
	return rendered[:i], true
}
