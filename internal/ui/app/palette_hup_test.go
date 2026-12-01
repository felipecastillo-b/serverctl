package app

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// TestPaletteOffersHup pins the P2 exposure: the process palette lists HUP
// next to TERM and KILL for the selected row.
func TestPaletteOffersHup(t *testing.T) {
	m := newProcessesModel(t)
	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyCtrlP})

	view := m.View()
	if !strings.Contains(view, "Send HUP to pid 2 (kthreadd)") {
		t.Fatalf("the Processes palette must offer HUP for the selected row:\n%s", view)
	}
}

// TestPaletteHupConfirmsDispatchesAndAudits drives the whole path: selecting
// HUP opens the same root confirmation as TERM/KILL, confirming dispatches
// actions.SignalHup, and the audit row keeps the process.signal vocabulary.
func TestPaletteHupConfirmsDispatchesAndAudits(t *testing.T) {
	m := newProcessesModel(t)
	dir := os.Getenv("XDG_STATE_HOME")

	calls := 0
	var gotPID int
	var gotSig actions.ProcessSignal
	m.signal = func(pid int, sig actions.ProcessSignal) error {
		calls++
		gotPID, gotSig = pid, sig
		return nil
	}

	m = openPaletteAction(t, m, "hup")
	if !m.confirmOpen {
		t.Fatal("selecting HUP must open the root confirmation")
	}
	if view := m.View(); !strings.Contains(view, "Send HUP") {
		t.Fatalf("the root confirmation must render the HUP question:\n%s", view)
	}

	m, cmd := send(t, m, runesKey("y"))
	if m.confirmOpen {
		t.Fatal("confirming must close the root confirmation")
	}
	if cmd == nil {
		t.Fatal("confirming must dispatch the signal")
	}
	result, ok := cmd().(screens.ProcessSignalResultMsg)
	if !ok {
		t.Fatalf("dispatch produced %T, want screens.ProcessSignalResultMsg", cmd())
	}
	m, _ = send(t, m, result)

	if calls != 1 || gotPID != 2 || gotSig != actions.SignalHup {
		t.Fatalf("dispatch = %d call(s) pid %d sig %v, want pid 2 HUP", calls, gotPID, gotSig)
	}
	if view := m.View(); !strings.Contains(view, "HUP sent to pid 2") {
		t.Fatalf("the result message must reach the processes status line:\n%s", view)
	}

	entries := readAuditEntries(t, dir)
	if len(entries) != 1 {
		t.Fatalf("audit log has %d entries, want 1: %+v", len(entries), entries)
	}
	if entry := entries[0]; entry.Action != "process.signal" || entry.Result != "confirmed" ||
		entry.Target != "pid 2 (kthreadd)" {
		t.Errorf("audit entry = %+v, want process.signal/pid 2 (kthreadd)/confirmed", entry)
	}
}
