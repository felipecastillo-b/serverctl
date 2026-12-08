# Records the README screen stills (dashboard, processes, services, storage,
# network) without extending the hero GIF with a screen tour.
#
# Run from the repository root, after `make build`:
#
#   vhs docs/screenshots.tape
#
# It writes the PNGs into docs/assets/ and a throwaway GIF under bin/, which
# is ignored. The app runs in deterministic --demo mode against
# docs/demo-config.yaml, so the theme, cadences and data do not depend on the
# recording host.
#
# Requires vhs (https://github.com/charmbracelet/vhs), which needs ttyd and
# ffmpeg on PATH.

Output bin/screenshots.gif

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

# Launch hidden: the shell prompt is not part of the stills.
Hide
Type "./bin/serverctl --demo -config docs/demo-config.yaml"
Enter
Sleep 3s
Show

# Dashboard: the second refresh round makes CPU usage measured.
Sleep 1.5s
Screenshot docs/assets/dashboard.png

# Processes: wait for the second collection round so CPU percentages are
# populated, then capture the unfiltered demo table.
Tab
Sleep 3s
Screenshot docs/assets/processes.png
Escape

# Services: demo data is immediate, so no systemd D-Bus wait is needed.
Hide
Tab
Sleep 1s
Show
Sleep 1s
Screenshot docs/assets/services.png

# Storage.
Hide
Ctrl+P
Type "stor"
Enter
Sleep 1s
Show
Sleep 1s
Screenshot docs/assets/storage.png

# Network: the palette jump is visible here, so the GIF also shows the
# command palette in action.
Ctrl+P
Sleep 500ms
Type "net"
Sleep 500ms
Enter
# The demo interface counters need a second round for the rate columns.
Sleep 4s
Screenshot docs/assets/network.png

# Quit hidden: the shell prompt must not be the last frame.
Hide
Type "q"
