package screens

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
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
