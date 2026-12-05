package screens_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/demo"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// TestAllWiresDemoActionsSafely proves the screen registry installs the demo
// unit manager and no-op audit sink: a direct Services lifecycle action
// simulates success and leaves no audit log behind.
func TestAllWiresDemoActionsSafely(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	list := screens.All(theme.Dark(), demo.Sources(), screens.DefaultCadences(), nil,
		screens.NavKeys{})
	services := list[screens.Services]

	// Services.Init batches collect + tick. Execute only the collect leg;
	// running the tick would sleep for the cadence.
	init := services.Init()
	if init == nil {
		t.Fatal("Services.Init returned nil")
	}
	batch, ok := init().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("Services.Init produced %T, want a non-empty tea.BatchMsg", init())
	}
	services, _ = services.Update(batch[0]())

	// Stop the selected unit (the first failed unit in demo order), then
	// confirm the screen-owned modal.
	services, _, handled := services.UpdateKey(runesKey("x"))
	if !handled {
		t.Fatal("x must open the Services stop confirmation")
	}
	_, cmd, handled := services.UpdateKey(runesKey("y"))
	if !handled || cmd == nil {
		t.Fatal("y must dispatch the simulated lifecycle action")
	}
	msg := cmd()
	result, ok := msg.(screens.UnitActionResultMsg)
	if !ok {
		t.Fatalf("dispatch produced %T, want screens.UnitActionResultMsg", msg)
	}
	if result.Err != nil {
		t.Fatalf("simulated stop failed: %v", result.Err)
	}

	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_STATE_HOME"), "serverctl", "audit.log")); !os.IsNotExist(err) {
		t.Fatalf("demo lifecycle action wrote the audit log: %v", err)
	}
}

func runesKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}
