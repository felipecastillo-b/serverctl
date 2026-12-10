package screens

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// withANSIColor runs the test with the ANSI profile so reverse-video
// attributes survive; TestMain's NO_COLOR keeps the default profile plain.
func withANSIColor(t *testing.T) {
	t.Helper()
	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

// TestMonoSelectionUsesReverse pins the no-color table cue: the cursor row
// reverses instead of carrying a background color, so it stays visible in a
// plain terminal, while the color palette keeps its background highlight.
func TestMonoSelectionUsesReverse(t *testing.T) {
	withANSIColor(t)

	mono := tableStyles(theme.Mono()).Selected.Render("row")
	if !strings.Contains(mono, "\x1b[7m") {
		t.Fatalf("mono selected row must use reverse video, got %q", mono)
	}
	if strings.Contains(mono, "\x1b[38;") || strings.Contains(mono, "\x1b[48;") {
		t.Fatalf("mono selected row must not emit color, got %q", mono)
	}

	colored := tableStyles(theme.Dark()).Selected.Render("row")
	if strings.Contains(colored, "\x1b[7m") {
		t.Fatalf("color selected row must keep its background, got %q", colored)
	}
}

// TestMonoLogsSelectionUsesReverse covers the log list's independent
// full-width selection bar.
func TestMonoLogsSelectionUsesReverse(t *testing.T) {
	withANSIColor(t)

	s := &logs{theme: theme.Mono()}
	got := s.selectedLine("entry")
	if !strings.Contains(got, "\x1b[7m") {
		t.Fatalf("mono log selection must use reverse video, got %q", got)
	}
	if strings.Contains(got, "\x1b[38;") || strings.Contains(got, "\x1b[48;") {
		t.Fatalf("mono log selection must not emit color, got %q", got)
	}
}
