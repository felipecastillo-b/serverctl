package input

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestMonoFilterClearsDefaultColors pins why the helper exists: bubbles'
// placeholder style carries an ANSI color that would leak into a NO_COLOR
// session, so mono mode clears it while the color themes keep it.
func TestMonoFilterClearsDefaultColors(t *testing.T) {
	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })

	render := func(th theme.Theme) string {
		f := NewFilter(th)
		f.Placeholder = "filter"
		f.Focus()
		return f.View()
	}

	mono := render(theme.Mono())
	if strings.Contains(mono, "\x1b[38;") || strings.Contains(mono, "\x1b[48;") {
		t.Fatalf("mono filter must not emit color, got %q", mono)
	}
	colored := render(theme.Dark())
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("color filter must keep its styled placeholder, got %q", colored)
	}
}
