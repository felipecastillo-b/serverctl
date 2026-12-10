package app

import (
	"os"
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// palettePreflightWarning is the fixture the app tests return from the
// injected preflight port.
var palettePreflightWarning = &actions.PreflightWarning{
	Reason:  "polkit requires interactive authentication; serverctl cannot prompt",
	Command: "sudo systemctl start sshd.service",
}

// fakePreflightUnitManager adds the optional preflight port to the fixture
// manager.
type fakePreflightUnitManager struct {
	fakeUnitManager
	verb    string
	unit    string
	warning *actions.PreflightWarning
}

func (f *fakePreflightUnitManager) Preflight(verb, unit string) *actions.PreflightWarning {
	f.verb, f.unit = verb, unit
	return f.warning
}

// TestNewWithOptionsDerivesUnitPreflight pins the live wiring: without an
// explicit override, the root model derives the preflight from the unit
// manager it was given.
func TestNewWithOptionsDerivesUnitPreflight(t *testing.T) {
	src := screens.SourcesFromSystem(collectors.New("../../collectors/testdata"))
	manager := &fakePreflightUnitManager{warning: palettePreflightWarning}
	src.Units = manager

	m := NewWithOptions(config.Config{}, Options{Sources: src})
	if m.unitPreflight == nil {
		t.Fatal("NewWithOptions must derive the preflight from Sources.Units")
	}
	if got := m.unitPreflight(screens.UnitRestart, "sshd.service"); got != palettePreflightWarning {
		t.Errorf("derived preflight returned %+v, want the manager warning", got)
	}
	if manager.verb != "restart" || manager.unit != "sshd.service" {
		t.Errorf("derived preflight called Preflight(%q, %q), want restart/sshd.service",
			manager.verb, manager.unit)
	}
}

// TestPaletteStartPreflightWarnsAndCopies pins the palette's advisory start
// path: the warning opens the root confirmation, c copies the exact command,
// and y still dispatches.
func TestPaletteStartPreflightWarnsAndCopies(t *testing.T) {
	m := newServicesPaletteModel(t)
	dir := os.Getenv("XDG_STATE_HOME")

	var gotAction screens.UnitAction
	var gotUnit string
	m.unitPreflight = func(action screens.UnitAction, unit string) *actions.PreflightWarning {
		gotAction, gotUnit = action, unit
		return palettePreflightWarning
	}
	var copied string
	m.copier = func(text string) { copied = text }
	calls := 0
	m.unitAction = func(screens.UnitAction, string) error {
		calls++
		return nil
	}

	m, _ = openUnitPaletteAction(t, m, "start")
	if !m.confirmOpen {
		t.Fatal("a preflight warning must open the root confirmation")
	}
	if calls != 0 {
		t.Fatalf("the warning must not dispatch before the decision, got %d call(s)", calls)
	}
	if gotAction != screens.UnitStart || gotUnit != "sshd.service" {
		t.Errorf("preflight got %s %q, want start sshd.service", gotAction, gotUnit)
	}
	for _, want := range []string{
		palettePreflightWarning.Reason,
		"Equivalent command:",
		palettePreflightWarning.Command,
		"try anyway",
		"copy",
	} {
		if view := m.View(); !strings.Contains(view, want) {
			t.Errorf("root confirmation missing %q:\n%s", want, view)
		}
	}

	m, cmd := send(t, m, runesKey("c"))
	if copied != palettePreflightWarning.Command {
		t.Errorf("copied %q, want %q", copied, palettePreflightWarning.Command)
	}
	if !m.confirmOpen {
		t.Fatal("copying must keep the root confirmation open")
	}
	if cmd != nil {
		t.Fatal("copying must not dispatch anything")
	}

	m, cmd = send(t, m, runesKey("y"))
	if m.confirmOpen {
		t.Fatal("y must close the root confirmation")
	}
	if cmd == nil {
		t.Fatal("y must dispatch the start")
	}
	msg := cmd()
	result, ok := msg.(screens.UnitActionResultMsg)
	if !ok {
		t.Fatalf("dispatch produced %T, want screens.UnitActionResultMsg", msg)
	}
	m, _ = send(t, m, result)

	if calls != 1 {
		t.Fatalf("dispatch calls = %d, want 1", calls)
	}
	if view := m.View(); !strings.Contains(view, "started sshd.service") {
		t.Fatalf("the result must reach the services status line:\n%s", view)
	}

	entries := readAuditEntries(t, dir)
	if len(entries) != 1 || entries[0].Action != "service.start" ||
		entries[0].Target != "sshd.service" || entries[0].Result != "confirmed" {
		t.Errorf("audit = %+v, want one confirmed start entry", entries)
	}
}

// TestPaletteStopPreflightUsesTheExistingConfirmation pins that a stop
// warning rides the confirmation the palette already opens and that denying
// it audits the denial.
func TestPaletteStopPreflightUsesTheExistingConfirmation(t *testing.T) {
	m := newServicesPaletteModel(t)
	dir := os.Getenv("XDG_STATE_HOME")

	warning := &actions.PreflightWarning{
		Reason:  "polkit requires interactive authentication",
		Command: "sudo systemctl stop sshd.service",
	}
	m.unitPreflight = func(action screens.UnitAction, unit string) *actions.PreflightWarning {
		if action != screens.UnitStop || unit != "sshd.service" {
			t.Errorf("preflight got %s %q, want stop sshd.service", action, unit)
		}
		return warning
	}
	called := false
	m.unitAction = func(screens.UnitAction, string) error {
		called = true
		return nil
	}

	m, _ = openUnitPaletteAction(t, m, "stop")
	if !m.confirmOpen {
		t.Fatal("stop must open the root confirmation")
	}
	if view := m.View(); !strings.Contains(view, warning.Command) {
		t.Fatalf("the confirmation must carry the equivalent command:\n%s", view)
	}

	m, cmd := send(t, m, runesKey("n"))
	if m.confirmOpen {
		t.Fatal("denying must close the root confirmation")
	}
	if cmd == nil {
		t.Fatal("denying must yield the cancellation result")
	}
	msg := cmd()
	result, ok := msg.(screens.UnitActionResultMsg)
	if !ok {
		t.Fatalf("denial produced %T, want screens.UnitActionResultMsg", msg)
	}
	if !result.Cancelled || result.Err != nil {
		t.Fatalf("denial result = %+v, want Cancelled with no error", result)
	}
	m, _ = send(t, m, result)

	if called {
		t.Fatal("a denied unit action must never reach the action layer")
	}
	if view := m.View(); !strings.Contains(view, "canceled") {
		t.Fatalf("denial must set the services status line to canceled:\n%s", view)
	}

	entries := readAuditEntries(t, dir)
	if len(entries) != 1 || entries[0].Action != "service.stop" ||
		entries[0].Target != "sshd.service" || entries[0].Result != "denied" {
		t.Errorf("audit = %+v, want one denied stop entry", entries)
	}
}
