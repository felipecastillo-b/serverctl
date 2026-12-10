package sidebar

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestMonoSelectionUsesReverse pins the no-color sidebar cue: the selected
// module reverses in addition to keeping its selection mark.
func TestMonoSelectionUsesReverse(t *testing.T) {
	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })

	m := testSidebar()
	view := m.View(theme.Mono(), 5)
	if !strings.Contains(view, "\x1b[7m") {
		t.Fatalf("mono sidebar selection must use reverse video:\n%q", view)
	}
	if strings.Contains(view, "\x1b[38;") || strings.Contains(view, "\x1b[48;") {
		t.Fatalf("mono sidebar must not emit color:\n%q", view)
	}
}
