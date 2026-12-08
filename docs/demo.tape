# Records the README hero GIF: the single-host core workflow.
#
# Run from the repository root, after `make build`:
#
#   vhs docs/demo.tape
#
# The app is recorded in deterministic --demo mode against
# docs/demo-config.yaml, so the theme, cadences and data do not depend on the
# recording host. The demo fixtures contain no live system data; demo actions
# are simulated and never touch the system or the audit log. The first line
# prints a representative `ssh demo@serverctl-demo` prompt so the GIF opens on
# the SSH workflow; it does not open a real connection.
#
# Requires vhs (https://github.com/charmbracelet/vhs), which needs ttyd and
# ffmpeg on PATH.

Output docs/assets/demo.gif

Set Shell bash
Set FontFamily "JetBrains Mono"
Set FontSize 16
Set Columns 120
Set Rows 34
Set Padding 16
Set Margin 0
Set Framerate 15
Set CursorBlink false
Set Theme { "name": "serverctl", "black": "#0f172a", "red": "#f87171", "green": "#34d399", "yellow": "#fbbf24", "blue": "#38bdf8", "magenta": "#818cf8", "cyan": "#22d3ee", "white": "#e2e8f0", "brightBlack": "#64748b", "brightRed": "#f87171", "brightGreen": "#34d399", "brightYellow": "#fbbf24", "brightBlue": "#38bdf8", "brightMagenta": "#818cf8", "brightCyan": "#22d3ee", "brightWhite": "#e2e8f0", "background": "#0f172a", "foreground": "#e2e8f0", "selection": "#334155", "cursor": "#e2e8f0" }

# SSH beat: print the session line, then start the demo binary. Everything is
# hidden until the shell has cleared the typed command, so no host prompt or
# launch command is ever recorded.
Hide
Type "clear; echo '$ ssh demo@serverctl-demo'; sleep 1.5; exec ./bin/serverctl --demo -config docs/demo-config.yaml"
Enter
Sleep 400ms
Show
Sleep 3s

# Dashboard: the attention panel lists the failed services, the full
# filesystem and the recent SSH failures. Enter jumps to the failed units.
Sleep 1s
Enter
Sleep 1s

# Services: the attention sort puts failed units first. Move to
# fail2ban.service, restart it behind the confirmation, and confirm.
Down
Sleep 500ms
Type "r"
Sleep 1s
Type "y"
Sleep 1s

# The action result lands on the status line. Leave and re-enter the module:
# a module switch re-collects, so the unit is active in the table.
Ctrl+P
Sleep 500ms
Type "dash"
Sleep 500ms
Enter
Sleep 2s

# Dashboard again: the attention panel now counts one failed unit instead of
# two, and the restarted unit is gone from the detail line.
Ctrl+P
Sleep 500ms
Type "serv"
Sleep 500ms
Enter
Sleep 2s

# Back on Services, the restarted unit sits in the active section.
Ctrl+P
Sleep 500ms
Type "logs"
Sleep 500ms
Enter
Sleep 1s

# Filter the journal to the restarted unit and open the selected entry.
Type "/"
Type "fail2ban"
Sleep 500ms
Enter
Sleep 1s
Enter
Sleep 1s

# Copy the detail; the panel confirms with a transient "copied".
Type "y"
Sleep 1s

# Quit hidden: the shell prompt must not be the GIF's last frame.
Hide
Escape
Sleep 300ms
Type "q"
