package doctor

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// terminalCheck reports the clipboard path without ever sending an OSC52
// sequence: copying would clobber the user's clipboard, so the check only
// detects the known blockers (dumb TERM, tmux set-clipboard off) and states
// what copy will do otherwise.
func terminalCheck(getenv func(string) string,
	run func(context.Context, string, ...string) ([]byte, error)) Check {
	return Check{Name: "terminal", Run: func(ctx context.Context) Result {
		term := getenv("TERM")
		if term == "" || term == "dumb" {
			return Result{
				Status: Warn,
				Detail: "TERM is not set to an ANSI terminal",
				Fix:    "export TERM=xterm-256color (or your terminal's terminfo name)",
			}
		}

		detail := "OSC52 copy is sent directly to " + term
		if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
			detail += " over SSH; the terminal must pass the sequence through"
		}
		if getenv("TMUX") == "" {
			return Result{Status: Pass, Detail: detail}
		}

		out, err := run(ctx, "tmux", "show-options", "-g", "set-clipboard")
		if err != nil {
			return Result{
				Status: Warn,
				Detail: fmt.Sprintf("tmux detected but set-clipboard could not be queried: %v", err),
				Fix:    "tmux set -g set-clipboard on (add it to ~/.tmux.conf)",
			}
		}

		value := lastField(string(out))
		if value == "" {
			return Result{
				Status: Warn,
				Detail: "tmux detected but set-clipboard could not be parsed",
				Fix:    "tmux set -g set-clipboard on (add it to ~/.tmux.conf)",
			}
		}
		if value == "off" {
			return Result{
				Status: Warn,
				Detail: "tmux set-clipboard is off; copy will not reach the host clipboard",
				Fix:    "tmux set -g set-clipboard on (add it to ~/.tmux.conf)",
			}
		}
		return Result{Status: Pass, Detail: "tmux set-clipboard is " + value + "; " + detail}
	}}
}

// lastField reads the value from `set-clipboard on` and similar tmux output.
func lastField(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

// runCommand is the production runner: a fixed command with a short timeout,
// never a shell.
func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}
