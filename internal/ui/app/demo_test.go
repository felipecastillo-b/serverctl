package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// newDemoProcessesModel boots the demo shell, lands on Processes and feeds
// its first collection round synchronously.
func newDemoProcessesModel(t *testing.T) Model {
	t.Helper()
	m := NewDemo(config.Config{})
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyTab}) // Dashboard → Processes
	if cmd == nil {
		t.Fatal("switching to Processes must fire its initial collection")
	}
	m, _ = send(t, m, cmd())
	return m
}

// auditLogPath is where the real action layer would create the audit log.
func auditLogPath() string {
	return filepath.Join(os.Getenv("XDG_STATE_HOME"), "serverctl", "audit.log")
}

func TestDemoHeaderMarksDemoMode(t *testing.T) {
	m := NewDemo(config.Default())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})

	view := m.View()
	for _, want := range []string{"serverctl demo", "demo@serverctl-demo"} {
		if !strings.Contains(view, want) {
			t.Errorf("demo header is missing %q:\n%s", want, view)
		}
	}
}

func TestDemoProcessSignalSimulatesWithoutAudit(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := newDemoProcessesModel(t)

	// The first demo row is PID 1 (systemd) before any CPU measurement.
	m, _ = send(t, m, runesKey("t"))
	if !strings.Contains(m.View(), "Send TERM") {
		t.Fatalf("the TERM confirmation must open on the demo process:\n%s", m.View())
	}

	m, cmd := send(t, m, runesKey("y"))
	if cmd == nil {
		t.Fatal("confirming must dispatch the simulated signal")
	}
	m, _ = send(t, m, cmd())

	if view := m.View(); !strings.Contains(view, "TERM sent to pid 1") {
		t.Errorf("the simulated result must reach the status line:\n%s", view)
	}
	if _, err := os.Stat(auditLogPath()); !os.IsNotExist(err) {
		t.Fatalf("demo signal wrote the audit log: %v", err)
	}
}

func TestDemoRootConfirmationSimulatesWithoutAudit(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	m := NewDemo(config.Default())

	// Build the pending unit action the palette would select, then answer
	// the root confirmation directly: this exercises the app audit gate and
	// the injected unit manager without needing a collected Services table.
	m.pendingAction = paletteAction{
		kind: paletteUnitLifecycle, action: screens.UnitStop, unit: "nginx.service",
	}
	m.confirm.Reset(m.paletteQuestion(m.pendingAction))
	m.confirmOpen = true

	m, cmd := send(t, m, runesKey("y"))
	if cmd == nil {
		t.Fatal("confirming must dispatch the simulated unit action")
	}
	msg := cmd()
	result, ok := msg.(screens.UnitActionResultMsg)
	if !ok {
		t.Fatalf("dispatch produced %T, want screens.UnitActionResultMsg", msg)
	}
	if result.Err != nil {
		t.Fatalf("simulated unit action failed: %v", result.Err)
	}
	if _, err := os.Stat(auditLogPath()); !os.IsNotExist(err) {
		t.Fatalf("demo unit action wrote the audit log: %v", err)
	}
}
