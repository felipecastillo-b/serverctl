# Records the README hero GIF and the still screenshots.
#
# Run from the repository root, after `make build`:
#
#   vhs docs/demo.tape
#
# The app is recorded against docs/demo-config.yaml so the theme and cadences
# do not depend on the recording host's user config. The data is live: the
# dashboard shows the recording machine's CPU, memory, kernel and sensors.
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

# Launch hidden: the shell prompt is not part of the demo.
Hide
Type "USER=demo ./bin/serverctl -config docs/demo-config.yaml"
Enter
Sleep 3s
Show

# Dashboard.
Sleep 1.5s
Screenshot docs/assets/dashboard.png

# Processes, filtered to root-owned processes so the screenshot does not
# expose the recording user's account name.
Tab
Sleep 2s
Type "/root"
Sleep 1s
Screenshot docs/assets/processes.png
Escape

# Services takes a few seconds on the first D-Bus query; wait hidden so the
# "collecting..." state does not dominate the GIF.
Hide
Tab
Sleep 10s
Show
Sleep 1s
Screenshot docs/assets/services.png

# Storage.
Hide
Ctrl+P
Type "stor"
Enter
Sleep 2s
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
# The live network round can lag on a loaded host; give it time before the still.
Sleep 4s
Screenshot docs/assets/network.png

# Quit hidden: the shell prompt must not be the GIF's last frame.
Hide
Type "q"
