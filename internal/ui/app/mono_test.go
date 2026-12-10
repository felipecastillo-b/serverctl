package app

import (
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// TestMonoModeUsesReverseAndHidesThemes pins the NO_COLOR runtime contract:
// the shell switches to the colorless palette, keeps its bars visible with
// reverse video, emits no color sequences, hides the color presets and
// ignores a preset switch for the session.
func TestMonoModeUsesReverseAndHidesThemes(t *testing.T) {
	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })

	m := NewWithOptions(demoGoldenConfig(), DemoOptions(true))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if !m.theme.Mono || m.theme.Name != "mono" {
		t.Fatalf("mono mode must select the mono palette, theme = %q mono = %v",
			m.theme.Name, m.theme.Mono)
	}

	view := m.View()
	if !strings.Contains(view, "\x1b[7m") {
		t.Fatalf("mono view must use reverse video for its bars:\n%s", view)
	}
	assertNoColorSGR(t, view)

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})
	if !m.palette.Open() {
		t.Fatal("ctrl+p must open the palette in mono mode")
	}
	paletteView := m.View()
	if strings.Contains(paletteView, "Theme:") {
		t.Fatalf("mono palette must hide the color presets:\n%s", paletteView)
	}
	assertNoColorSGR(t, paletteView)

	if got := m.setTheme("gruvbox"); !got.theme.Mono {
		t.Fatalf("a preset switch must not reintroduce color in mono mode, theme = %q", got.theme.Name)
	}
}

// assertNoColorSGR fails when the view carries a foreground or background
// color sequence (256-color, truecolor or the basic 16-color forms). Bold,
// reverse and resets are allowed.
func assertNoColorSGR(t *testing.T, view string) {
	t.Helper()
	for _, seq := range []string{"\x1b[38;", "\x1b[48;"} {
		if strings.Contains(view, seq) {
			t.Fatalf("mono view must not emit color (%q):\n%s", seq, view)
		}
	}
	for code := 30; code <= 37; code++ {
		if strings.Contains(view, "\x1b["+strconv.Itoa(code)+"m") ||
			strings.Contains(view, "\x1b["+strconv.Itoa(code+60)+"m") {
			t.Fatalf("mono view must not emit color (SGR %d/%d):\n%s", code, code+60, view)
		}
	}
	for code := 40; code <= 47; code++ {
		if strings.Contains(view, "\x1b["+strconv.Itoa(code)+"m") ||
			strings.Contains(view, "\x1b["+strconv.Itoa(code+60)+"m") {
			t.Fatalf("mono view must not emit color (SGR %d/%d):\n%s", code, code+60, view)
		}
	}
}
