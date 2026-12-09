package screens

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// copyFeedbackDuration is how long the transient "copied" note stays on
// screen. OSC52 is fire-and-forget: the terminal receives the sequence, but
// the app has no portable confirmation that the clipboard accepted it.
const copyFeedbackDuration = 2 * time.Second

// Copier writes one plain-text payload to the user's clipboard. Production
// points it at termenv.Copy (OSC52); tests inject a recorder.
type Copier func(string)

// DefaultCopier sends text through termenv's OSC52 clipboard support. It
// automatically wraps the sequence for screen/tmux when TERM says so.
func DefaultCopier(text string) { termenv.Copy(text) }

// copyClearMsg clears one screen's transient copy note. The sequence keeps a
// second copy command from being cleared by the first command's timer.
type copyClearMsg struct{ seq int }

// copyFeedbackCmd schedules the clear of the transient note for seq.
func copyFeedbackCmd(seq int) tea.Cmd {
	return tea.Tick(copyFeedbackDuration, func(time.Time) tea.Msg {
		return copyClearMsg{seq: seq}
	})
}

// copyNote is the transient "copied" note every copying screen shows. A
// screen embeds it, feeds its clear message to clear, and renders status
// in its own status line.
type copyNote struct {
	status string
	seq    int
}

// arm marks a copy and schedules the note's clear. A newer copy bumps the
// sequence so an older timer cannot clear its note.
func (n *copyNote) arm() tea.Cmd {
	n.seq++
	n.status = "copied"
	return copyFeedbackCmd(n.seq)
}

// clear drops the note when msg belongs to the latest copy.
func (n *copyNote) clear(msg copyClearMsg) {
	if msg.seq == n.seq {
		n.status = ""
	}
}

// appendCopyNote appends the transient copy note to a status line, if one
// is armed. The note reads muted like the rest of the footer summary.
func appendCopyNote(line, note string, muted lipgloss.Style) string {
	if note == "" {
		return line
	}
	return line + " · " + muted.Render(note)
}

// selectedIndex maps the table cursor to an index in the view slice that
// backs it, reporting false when the view is empty or the cursor is out of
// range. An empty listing must never reach the copier or arm feedback.
func selectedIndex(cursor, n int) (int, bool) {
	return cursor, cursor >= 0 && cursor < n
}
