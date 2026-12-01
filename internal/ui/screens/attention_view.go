package screens

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

// attentionBlock renders the dashboard panel: a header with the
// per-source error notes, then one row per category. The selected
// actionable row carries the marker; the render records the row Ys so
// the mouse hits the same rows the keyboard walks.
func (d *dashboard) attentionBlock(width int) []string {
	d.attention.rowY = nil

	muted := lipgloss.NewStyle().Foreground(d.theme.Muted)
	label := lipgloss.NewStyle().Foreground(d.theme.Secondary)
	danger := lipgloss.NewStyle().Foreground(d.theme.Danger)
	warning := lipgloss.NewStyle().Foreground(d.theme.Warning)
	success := lipgloss.NewStyle().Foreground(d.theme.Success)
	accent := lipgloss.NewStyle().Foreground(d.theme.Accent)

	note, showValues := d.attentionNote(muted, danger)
	head := label.Render("Attention")
	if note != "" {
		head += "  " + note
	}

	// The load row comes from the live snapshot, not from the slow
	// sources: render it even when every slow source failed, so a
	// degraded round still shows the one value it can trust.
	items := d.attentionItems()
	if len(items) == 0 {
		if !showValues || len(d.attention.errs) > 0 {
			return []string{head}
		}
		return []string{head + "  " + success.Render("all clear")}
	}

	titleW := 0
	for _, item := range items {
		if w := utf8.RuneCountInString(item.title); w > titleW {
			titleW = w
		}
	}
	if titleW > 32 {
		titleW = 32
	}
	if width > 0 && titleW > width-4 {
		titleW = width - 4
	}
	if titleW < 1 {
		titleW = 1
	}

	lines := make([]string, 0, 1+len(items))
	lines = append(lines, head)
	cursor := d.attention.cursor
	selectableIndex := 0
	for _, item := range items {
		marker := "  "
		if item.selectable {
			if selectableIndex == cursor {
				marker = accent.Render("▸") + " "
			}
			selectableIndex++
		}

		titleStyle := label
		switch item.severity {
		case attentionDanger:
			titleStyle = danger
		case attentionWarning:
			titleStyle = warning
		}
		title := fmt.Sprintf("%-*s", titleW, clipRunes(item.title, titleW))
		detailW := 0
		if width > 0 {
			detailW = width - 2 - titleW - 2
		}
		detail := clipRunes(item.detail, detailW)

		line := marker + titleStyle.Render(title)
		if detail != "" {
			line += "  " + muted.Render(detail)
		}
		line = strings.TrimRight(line, " ")

		if item.selectable {
			d.attention.rowY = append(d.attention.rowY, len(lines))
		}
		lines = append(lines, line)
	}
	return lines
}

// attentionNote renders the panel's status annotation and reports
// whether the panel has values to render. Failed sources keep their last
// good rows and name their error plus the age of those rows; before the
// first round the muted collecting note stands alone.
func (d *dashboard) attentionNote(muted, danger lipgloss.Style) (string, bool) {
	if len(d.attention.errs) > 0 {
		parts := make([]string, 0, len(d.attention.errs))
		show := false
		for _, source := range []string{attentionSourceUnits, attentionSourceFilesystems, attentionSourceSSH} {
			err, failed := d.attention.errs[source]
			if !failed {
				continue
			}
			part := source + " " + danger.Render(statusErrorText(err))
			if good, ok := d.attention.lastGood[source]; ok && !good.IsZero() {
				part += " " + muted.Render(staleSince(good))
				show = true
			}
			parts = append(parts, part)
		}
		if show {
			return strings.Join(parts, " · "), true
		}
		return strings.Join(parts, " · "), false
	}
	if !d.attention.loaded {
		return loadingStatus(muted), false
	}
	return "", true
}
