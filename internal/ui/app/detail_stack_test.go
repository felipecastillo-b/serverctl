package app

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
	"github.com/felipecastillo-b/serverctl/internal/ui/sidebar"
)

// pushDetail activates Processes and pushes the static detail the
// processes screen will emit once drill-down lands in S3.
func pushDetail(t *testing.T) Model {
	t.Helper()
	m := newProcessesModel(t)
	m, _ = send(t, m, screens.OpenDetailMsg{
		Title: "Process 42",
		Lines: []string{"pid 42", "name kthreadd"},
	})
	return m
}

func TestOpenDetailPushesStaticView(t *testing.T) {
	m := pushDetail(t)

	if got := m.topScreen().Title(); got != "Process 42" {
		t.Fatalf("top title = %q, want %q", got, "Process 42")
	}
	view := m.View()
	if !strings.Contains(view, "name kthreadd") {
		t.Fatalf("detail lines missing from view:\n%s", view)
	}
	if !strings.Contains(view, "Process 42") {
		t.Fatalf("header title missing from view:\n%s", view)
	}
	if m.active != screens.Processes {
		t.Errorf("active screen = %v, want Processes", m.active)
	}
	if got := m.sidebar.Selected(); got != screens.Processes {
		t.Errorf("sidebar selection = %v, want Processes", got)
	}
	if len(m.stack) != 1 {
		t.Fatalf("stack length = %d, want 1", len(m.stack))
	}
}

func TestEscPopsAndReinitsModule(t *testing.T) {
	m := pushDetail(t)

	m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if got := m.topScreen().Title(); got != "Processes" {
		t.Fatalf("top title after esc = %q, want Processes", got)
	}
	if len(m.stack) != 0 {
		t.Fatalf("stack length after esc = %d, want 0", len(m.stack))
	}
	if m.active != screens.Processes {
		t.Errorf("active screen = %v, want Processes", m.active)
	}
	if cmd == nil {
		t.Fatal("popping the last screen must re-init the module")
	}
}

func TestKeysReachTheDetailNotTheHiddenBase(t *testing.T) {
	m := pushDetail(t)

	m, _ = send(t, m, runesKey("k"))
	view := m.View()
	if strings.Contains(view, "Send KILL") {
		t.Fatalf("detail leaked the key to the hidden Processes screen:\n%s", view)
	}
	if !strings.Contains(view, "name kthreadd") {
		t.Fatalf("detail view lost its lines after a keypress:\n%s", view)
	}
}

func TestModuleSwitchClearsTheStack(t *testing.T) {
	m := pushDetail(t)

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.active != screens.Services {
		t.Fatalf("active screen = %v, want Services", m.active)
	}
	if len(m.stack) != 0 {
		t.Fatalf("stack length after module switch = %d, want 0", len(m.stack))
	}
	if view := m.View(); strings.Contains(view, "name kthreadd") {
		t.Fatalf("switched module still renders the abandoned detail:\n%s", view)
	}
}

// TestProcessesEnterOpensDetailStack drives the S3 drill-down end to
// end: enter on the selected process row emits the detail message, the
// shell pushes it onto the S2 stack and renders it, and esc pops back to
// the processes table.
func TestProcessesEnterOpensDetailStack(t *testing.T) {
	m := newProcessesModel(t)

	m, cmd := send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter on a selected row must emit the detail command")
	}
	m, _ = send(t, m, cmd())
	if len(m.stack) != 1 {
		t.Fatalf("stack length = %d, want 1", len(m.stack))
	}
	view := m.View()
	if !strings.Contains(view, "PID:") {
		t.Fatalf("detail view missing the aligned fields:\n%s", view)
	}
	if !strings.Contains(view, "kthreadd") {
		t.Fatalf("detail view missing the selected fixture process:\n%s", view)
	}

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.stack) != 0 {
		t.Fatalf("esc must pop the detail, stack length = %d", len(m.stack))
	}
	if view := m.View(); !strings.Contains(view, "CPU%") {
		t.Fatalf("esc must return to the processes table:\n%s", view)
	}
}

func TestHelpShowsTopScreenHints(t *testing.T) {
	m := pushDetail(t)

	m, _ = send(t, m, runesKey("?"))
	if !m.showHelp {
		t.Fatal("? should open the help overlay")
	}
	view := m.View()
	if !strings.Contains(view, "Global") {
		t.Fatalf("help overlay missing the global section:\n%s", view)
	}
	if strings.Contains(view, "sort by cpu") {
		t.Fatalf("help overlay lists the hidden base module's hints:\n%s", view)
	}
}

// TestDetailScrollsFromTheShell drives the P2 scroll path end to end: a
// pushed detail claims the wheel and the navigation keys inside the content
// pane, the sidebar selection stays put, and esc still pops.
func TestDetailScrollsFromTheShell(t *testing.T) {
	m := newProcessesModel(t)
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d", i+1)
	}
	m, _ = send(t, m, screens.OpenDetailMsg{Title: "Log entry", Lines: lines})

	before := m.View()
	if !strings.Contains(before, "line 01") {
		t.Fatalf("pushed detail must start at the first line:\n%s", before)
	}
	if !strings.Contains(before, "of 60") {
		t.Fatalf("pushed detail must show its overflow status:\n%s", before)
	}

	wheel := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown,
		X: sidebar.Width + 2, Y: 2}
	m, _ = send(t, m, wheel)
	after := m.View()
	if after == before {
		t.Fatal("the wheel must scroll a pushed detail")
	}
	if strings.Contains(after, "line 01") {
		t.Errorf("one wheel notch must hide the first line:\n%s", after)
	}
	if got := m.sidebar.Selected(); got != screens.Processes {
		t.Errorf("sidebar selection = %v after a detail scroll, want Processes", got)
	}

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyDown})
	if view := m.View(); strings.Contains(view, "line 02") {
		t.Errorf("the arrow key must scroll the detail too:\n%s", view)
	}

	m, _ = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.stack) != 0 {
		t.Fatalf("esc must still pop the detail, stack length = %d", len(m.stack))
	}
}

// TestHelpShowsDetailScrollHints proves the help overlay exposes the detail
// bindings while the detail owns the pane.
func TestHelpShowsDetailScrollHints(t *testing.T) {
	m := pushDetail(t)

	m, _ = send(t, m, runesKey("?"))
	view := m.View()
	for _, want := range []string{"scroll", "page", "half page", "first/last"} {
		if !strings.Contains(view, want) {
			t.Errorf("help overlay missing the detail hint %q:\n%s", want, view)
		}
	}
}
