package app

import (
	"fmt"
	"os"
	"os/user"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
)

// headerIdentity resolves the "user@host" label the shell shows at the right
// of the header. The user comes from $USER, the login environment every
// interactive SSH session sets, with the current passwd entry as a fallback
// for environments without it. The host comes from the system collector, so
// fixture-backed tests see the fixture hostname. A missing component degrades
// the label to the one available and an empty result leaves the header as it
// was before P2.
func headerIdentity(sys collectors.System) string {
	login := strings.TrimSpace(os.Getenv("USER"))
	if login == "" {
		if current, err := user.Current(); err == nil {
			login = current.Username
		}
	}
	host, err := sys.Hostname()
	if err != nil {
		host = ""
	}
	return composeIdentity(login, strings.TrimSpace(host))
}

// composeIdentity joins the available identity parts: "user@host" when both
// exist, the one present otherwise, and "" when neither does.
func composeIdentity(login, host string) string {
	switch {
	case login != "" && host != "":
		return login + "@" + host
	case host != "":
		return host
	default:
		return login
	}
}

// headerView renders the top bar: the program name and top screen title on
// the left, the user@host identity right-aligned, all under the theme's
// primary background. The title is primary: it is truncated first and the
// identity is dropped whole when the bar cannot hold both with at least one
// separating cell. The rendered line is always exactly width cells.
func (m Model) headerView() string {
	width := m.width
	if width <= 0 {
		return ""
	}
	appName := " serverctl"
	if m.demo {
		appName += " demo"
	}
	left := ansi.Truncate(fmt.Sprintf("%s › %s", appName, m.topScreen().Title()), width, "…")
	leftWidth := ansi.StringWidth(left)

	line := left
	if m.identity != "" {
		right := m.identity + " "
		if gap := width - leftWidth - ansi.StringWidth(right); gap >= 1 {
			line = left + strings.Repeat(" ", gap) + right
		}
	}

	header := lipgloss.NewStyle().
		Background(m.theme.Primary).
		Foreground(m.theme.Background).
		Bold(true)
	if m.theme.Mono {
		// Without color the header bar would vanish: reverse it so the
		// title band stays visible.
		header = header.Reverse(true)
	}
	return header.
		Width(width).
		MaxWidth(width).
		Render(line)
}
