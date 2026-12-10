package palette

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestMonoSelectedRowUsesReverse pins the no-color palette cue: the
// highlighted result reverses instead of carrying the accent background.
func TestMonoSelectedRowUsesReverse(t *testing.T) {
	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })

	m := New([]string{"Dashboard", "Processes"}, theme.Mono())
	m.Show()
	view := m.View(80, 12)
	if !strings.Contains(view, "\x1b[7m") {
		t.Fatalf("mono palette selection must use reverse video:\n%s", view)
	}
	if strings.Contains(view, "\x1b[38;") || strings.Contains(view, "\x1b[48;") {
		t.Fatalf("mono palette must not emit color:\n%s", view)
	}
}
