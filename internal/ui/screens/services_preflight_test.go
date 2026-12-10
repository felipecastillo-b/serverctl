package screens

import (
	"strings"
	"testing"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/ui/confirm"
)

// preflightWarning is the fixture the screen tests return from the injected
// preflight port.
var preflightWarning = &actions.PreflightWarning{
	Reason:  "polkit requires interactive authentication; serverctl cannot prompt",
	Command: "sudo systemctl restart mysql.service",
}

// TestServicesPreflightWarnsOnStart pins the advisory start path: the
// warning opens a modal before dispatch, c copies without resolving, and y
// still dispatches the start.
func TestServicesPreflightWarnsOnStart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	manager := &fakeManager{}
	s := newServicesScreen(t, &fakeLister{units: unitFixture}, manager)

	var gotAction UnitAction
	var gotUnit string
	s.setPreflight(func(action UnitAction, unit string) *actions.PreflightWarning {
		gotAction, gotUnit = action, unit
		return preflightWarning
	})
	var copied string
	s.setCopier(func(text string) { copied = text })

	updated, cmd, handled := s.UpdateKey(keyMsg("s"))
	s = updated.(*services)
	if !handled || !s.modalOpen {
		t.Fatal("a preflight warning must open the advisory modal")
	}
	if cmd != nil {
		t.Fatal("the warning must not dispatch before the user decides")
	}
	if gotAction != unitStart || gotUnit != "mysql.service" {
		t.Errorf("preflight got %s %q, want start mysql.service", gotAction, gotUnit)
	}
	if manager.verb != "" {
		t.Errorf("manager must not run before the decision, got %s %q", manager.verb, manager.name)
	}

	out := s.View(80, 24)
	for _, want := range []string{
		preflightWarning.Reason,
		"Equivalent command:",
		preflightWarning.Command,
		"try anyway",
		"cancel",
		"copy",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("modal view missing %q:\n%s", want, out)
		}
	}

	updated, cmd, handled = s.UpdateKey(keyMsg("c"))
	s = updated.(*services)
	if !handled {
		t.Fatal("c must be handled by the modal")
	}
	if copied != preflightWarning.Command {
		t.Errorf("copied %q, want %q", copied, preflightWarning.Command)
	}
	if !s.modalOpen || s.modal.Decision() != confirm.Pending {
		t.Fatal("copying must keep the modal open and pending")
	}
	if cmd != nil {
		t.Fatal("copying must not dispatch anything")
	}

	updated, cmd, handled = s.UpdateKey(keyMsg("y"))
	s = updated.(*services)
	if !handled || s.modalOpen {
		t.Fatal("y must close the advisory modal")
	}
	if cmd == nil {
		t.Fatal("y must dispatch the start")
	}
	s.Update(cmd())
	if manager.verb != unitStart || manager.name != "mysql.service" {
		t.Errorf("manager got %s %q, want start mysql.service", manager.verb, manager.name)
	}
	if s.status != "started mysql.service" {
		t.Errorf("status = %q, want started mysql.service", s.status)
	}
}

// TestServicesPreflightWarnsOnRestartAndDenies pins that stop/restart get
// the same warning on their existing confirmation modal, and that denying
// it still audits a denial and dispatches nothing.
func TestServicesPreflightWarnsOnRestartAndDenies(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)

	manager := &fakeManager{}
	s := newServicesScreen(t, &fakeLister{units: unitFixture}, manager)

	var gotAction UnitAction
	var gotUnit string
	s.setPreflight(func(action UnitAction, unit string) *actions.PreflightWarning {
		gotAction, gotUnit = action, unit
		return preflightWarning
	})

	updated, cmd, handled := s.UpdateKey(keyMsg("r"))
	s = updated.(*services)
	if !handled || !s.modalOpen || cmd != nil {
		t.Fatal("restart must open the advisory modal without dispatching")
	}
	if gotAction != unitRestart || gotUnit != "mysql.service" {
		t.Errorf("preflight got %s %q, want restart mysql.service", gotAction, gotUnit)
	}
	if out := s.View(80, 24); !strings.Contains(out, preflightWarning.Command) {
		t.Errorf("restart modal missing the equivalent command:\n%s", out)
	}

	updated, cmd, handled = s.UpdateKey(keyMsg("n"))
	s = updated.(*services)
	if !handled || s.modalOpen {
		t.Fatal("n must close the advisory modal")
	}
	if cmd != nil {
		t.Error("a denial must not dispatch")
	}
	if manager.verb != "" {
		t.Errorf("manager must not run on denial, got %s %q", manager.verb, manager.name)
	}
	if s.status != "canceled" {
		t.Errorf("status = %q, want canceled", s.status)
	}

	entries := readAudit(t, dir)
	if len(entries) != 1 || entries[0].Action != unitRestart.Action() ||
		entries[0].Target != "mysql.service" || entries[0].Result != "denied" {
		t.Errorf("audit = %+v, want one denied restart entry", entries)
	}
}

// fakePreflightManager proves the adapter between the manager port and the
// optional preflight port.
type fakePreflightManager struct {
	fakeManager
	verb    string
	unit    string
	warning *actions.PreflightWarning
}

func (f *fakePreflightManager) Preflight(verb, unit string) *actions.PreflightWarning {
	f.verb, f.unit = verb, unit
	return f.warning
}

// TestUnitPreflightAdapter pins the type assertion the live wiring relies
// on: a manager that implements the optional port is adapted, and a plain
// manager disables the preflight.
func TestUnitPreflightAdapter(t *testing.T) {
	warning := &actions.PreflightWarning{Reason: "reason", Command: "sudo systemctl restart nginx.service"}
	manager := &fakePreflightManager{warning: warning}
	preflight := UnitPreflight(manager)
	if preflight == nil {
		t.Fatal("a manager with Preflight must produce an adapter")
	}
	if got := preflight(unitRestart, "nginx.service"); got != warning {
		t.Errorf("adapter returned %+v, want the manager warning", got)
	}
	if manager.verb != "restart" || manager.unit != "nginx.service" {
		t.Errorf("adapter called Preflight(%q, %q), want restart/nginx.service", manager.verb, manager.unit)
	}
	if UnitPreflight(&fakeManager{}) != nil {
		t.Error("a manager without Preflight must disable the adapter")
	}
}

// TestServicesPreflightNilKeepsTheOldFlow pins that an authorized/nil
// preflight changes nothing: start dispatches directly and restart keeps
// the plain confirmation without the advisory detail.
func TestServicesPreflightNilKeepsTheOldFlow(t *testing.T) {
	manager := &fakeManager{}
	s := newServicesScreen(t, &fakeLister{units: unitFixture}, manager)
	s.setPreflight(func(UnitAction, string) *actions.PreflightWarning { return nil })

	updated, cmd, handled := s.UpdateKey(keyMsg("s"))
	s = updated.(*services)
	if !handled || s.modalOpen || cmd == nil {
		t.Fatal("nil preflight must keep start direct and modal-free")
	}

	updated, cmd, handled = s.UpdateKey(keyMsg("r"))
	s = updated.(*services)
	if !handled || !s.modalOpen || cmd != nil {
		t.Fatal("nil preflight must keep the ordinary restart confirmation")
	}
	if out := s.View(80, 24); strings.Contains(out, "Equivalent command:") {
		t.Errorf("ordinary confirmation leaked the preflight detail:\n%s", out)
	}
}
