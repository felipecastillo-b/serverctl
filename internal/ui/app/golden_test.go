package app

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/charmbracelet/x/exp/teatest"

	"github.com/felipecastillo-b/serverctl/internal/config"
)

// TestMain pins the renderer to the plain profile before any view is
// composed: the demo goldens freeze layout, not color, and NO_COLOR keeps
// lipgloss from emitting ANSI escapes. It must run before m.Run so the
// renderer's lazy profile detection sees it.
func TestMain(m *testing.M) {
	if err := os.Setenv("NO_COLOR", "1"); err != nil {
		fmt.Fprintln(os.Stderr, "set NO_COLOR:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// demoGoldenConfig pins the shell cadence to one second so the golden tests
// only wait for one measurement round after the first collection.
func demoGoldenConfig() config.Config {
	cfg := config.Default()
	cfg.RefreshSeconds = 1
	return cfg
}

// finalDemoView waits for marker, quits the test model and returns the final
// rendered view. Marker must prove the expected round landed through the real
// Bubble Tea router, not just a static initial frame.
func finalDemoView(t *testing.T, newModel func() Model, key *tea.KeyMsg, marker string) string {
	t.Helper()
	tm := teatest.NewTestModel(t, newModel(), teatest.WithInitialTermSize(120, 34))
	if key != nil {
		tm.Send(*key)
	}
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte(marker))
	}, teatest.WithDuration(10*time.Second))
	tm.Send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	final := tm.FinalModel(t)
	model, ok := final.(Model)
	if !ok {
		t.Fatalf("final model = %T, want app.Model", final)
	}
	return model.View()
}

func TestGoldenDemoDashboard(t *testing.T) {
	view := finalDemoView(t, func() Model {
		return NewDemo(demoGoldenConfig())
	}, nil, "total")
	golden.RequireEqual(t, []byte(view))
}

func TestGoldenDemoProcesses(t *testing.T) {
	tab := tea.KeyMsg{Type: tea.KeyTab}
	view := finalDemoView(t, func() Model {
		return NewDemo(demoGoldenConfig())
	}, &tab, "17.5")
	golden.RequireEqual(t, []byte(view))
}
