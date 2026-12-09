package screens

import (
	"context"
	"io"
	"os/exec"
	"strings"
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

// Local clipboard fallback tools and their resolution order. They are
// opt-in through the config's clipboard_fallback key; OSC52 remains the
// default.
const (
	clipboardAuto   = "auto"
	clipboardWlCopy = "wl-copy"
	clipboardXclip  = "xclip"
	clipboardXsel   = "xsel"
)

// clipboardToolOrder is the auto-detection order: Wayland first, then the
// two X11 selections.
var clipboardToolOrder = []string{clipboardWlCopy, clipboardXclip, clipboardXsel}

// clipboardToolTimeout bounds one fallback invocation. The tools fork into
// the background by design, so the wait is only for the launcher; a stuck
// tool must never freeze the TUI.
const clipboardToolTimeout = 2 * time.Second

// clipboardRun executes one clipboard tool, feeding it text on stdin. It
// is a seam so tests never execute a real clipboard tool.
type clipboardRun func(ctx context.Context, path string, args []string, stdin io.Reader) error

// clipboardTool is one resolved fallback candidate.
type clipboardTool struct {
	name string
	path string
	args []string
}

// NewCopier resolves the configured clipboard mode into the Copier the
// shell injects into every copying screen. Empty and "osc52" return the
// OSC52 default; a tool name or "auto" prefers local tools and falls back
// to OSC52 when every candidate is missing or fails.
//
// The fallback is deliberately narrow: tools are resolved once from PATH
// and receive the text on stdin (never argv, which other local processes
// can read); their output is discarded so nothing can corrupt the TUI; and
// a short timeout bounds a stuck binary. The caller opted in through the
// config file, accepting that a compromised PATH executes code with the
// user's privileges and that the local clipboard may be readable by other
// GUI clients or persisted by clipboard managers.
func NewCopier(mode string) Copier {
	tools := clipboardTools(mode, exec.LookPath)
	if len(tools) == 0 {
		return DefaultCopier
	}
	return fallbackCopier(tools, DefaultCopier, defaultClipboardRun)
}

// clipboardTools resolves mode to the candidates to try in order. Empty
// and "osc52" yield none; auto yields every tool found in clipboardToolOrder
// (so an installed wl-copy that cannot reach a compositor never blocks an
// xclip that can); an explicit tool yields itself when found. look is
// exec.LookPath in production and a fake in tests.
func clipboardTools(mode string, look func(string) (string, error)) []clipboardTool {
	switch mode {
	case "", "osc52":
		return nil
	case clipboardAuto:
		var tools []clipboardTool
		for _, name := range clipboardToolOrder {
			if path, err := look(name); err == nil {
				tools = append(tools, clipboardTool{
					name: name, path: path, args: clipboardToolArgs(name),
				})
			}
		}
		return tools
	default:
		path, err := look(mode)
		if err != nil {
			return nil
		}
		return []clipboardTool{{name: mode, path: path, args: clipboardToolArgs(mode)}}
	}
}

// clipboardToolArgs returns the argv that makes tool read the clipboard
// from stdin. wl-copy's default is the clipboard selection.
func clipboardToolArgs(tool string) []string {
	switch tool {
	case clipboardXclip:
		return []string{"-selection", "clipboard"}
	case clipboardXsel:
		return []string{"--clipboard", "--input"}
	default:
		return nil
	}
}

// fallbackCopier tries each candidate in order and emits osc52 when all of
// them fail. One deadline bounds the whole attempt, so a stuck tool cannot
// freeze the TUI. run is injected so tests never execute a real clipboard
// tool.
func fallbackCopier(tools []clipboardTool, osc52 Copier, run clipboardRun) Copier {
	return func(text string) {
		ctx, cancel := context.WithTimeout(context.Background(), clipboardToolTimeout)
		defer cancel()
		for _, tool := range tools {
			if err := run(ctx, tool.path, tool.args, strings.NewReader(text)); err == nil {
				return
			}
		}
		osc52(text)
	}
}

// defaultClipboardRun executes one clipboard tool with the text on stdin,
// discarding its stdout and stderr so the child can never write into the
// TUI.
func defaultClipboardRun(ctx context.Context, path string, args []string, stdin io.Reader) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = stdin
	return cmd.Run()
}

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
