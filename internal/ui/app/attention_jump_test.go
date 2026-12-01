package app

import (
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
)

// focusRecorder is a screen that records the attention focus the shell
// delivers and how often it was initialized.
type focusRecorder struct {
	focused screens.AttentionKind
	inits   int
}

func (f *focusRecorder) Init() tea.Cmd {
	f.inits++
	return func() tea.Msg { return focusRecorderInitMsg{} }
}

func (f *focusRecorder) Update(tea.Msg) (screens.Screen, tea.Cmd) { return f, nil }

func (f *focusRecorder) UpdateKey(tea.KeyMsg) (screens.Screen, tea.Cmd, bool) {
	return f, nil, false
}

func (f *focusRecorder) UpdateMouse(tea.MouseMsg) (screens.Screen, tea.Cmd, bool) {
	return f, nil, false
}

func (f *focusRecorder) View(int, int) string { return "" }

func (f *focusRecorder) Title() string { return "Services" }

func (f *focusRecorder) Hints() []key.Binding { return nil }

func (f *focusRecorder) FocusAttention(kind screens.AttentionKind) { f.focused = kind }

type focusRecorderInitMsg struct{}

var _ screens.Screen = (*focusRecorder)(nil)
var _ screens.AttentionFocuser = (*focusRecorder)(nil)

// TestJumpMsgActivatesModuleClearsStackAndFocuses pins the shell side of
// the attention jump: the target module becomes active, the sidebar
// follows, a pushed detail is dropped, the screen is initialized and the
// attention focus is delivered.
func TestJumpMsgActivatesModuleClearsStackAndFocuses(t *testing.T) {
	m := NewWithSystem(config.Default(), collectors.New("/nonexistent-fixtures"))
	rec := &focusRecorder{}
	m.screens[screens.Services] = rec
	m.stack = []screens.Screen{screens.NewDetail("Detail", []string{"line"})}
	m.active = screens.Dashboard

	m, cmd := send(t, m, screens.JumpMsg{
		ID:        screens.Services,
		Attention: screens.AttentionFailedUnits,
	})

	if m.active != screens.Services {
		t.Errorf("active = %v, want Services", m.active)
	}
	if got := m.sidebar.Selected(); got != screens.Services {
		t.Errorf("sidebar selection = %v, want Services", got)
	}
	if len(m.stack) != 0 {
		t.Errorf("stack length = %d, want the pushed detail cleared", len(m.stack))
	}
	if rec.focused != screens.AttentionFailedUnits {
		t.Errorf("focus = %q, want failed-units", rec.focused)
	}
	if rec.inits != 1 {
		t.Errorf("target Init calls = %d, want 1", rec.inits)
	}
	if cmd == nil {
		t.Fatal("the jump must return the target screen's Init command")
	}
	if _, ok := cmd().(focusRecorderInitMsg); !ok {
		t.Errorf("jump command produced %T, want the target Init message", cmd())
	}
}

// TestJumpMsgPlainModuleLeavesFocusAlone pins the best-effort contract:
// a jump without an attention kind still activates the module and never
// calls the focus contract. A target without the contract must not
// panic either.
func TestJumpMsgPlainModuleLeavesFocusAlone(t *testing.T) {
	m := NewWithSystem(config.Default(), collectors.New("/nonexistent-fixtures"))
	rec := &focusRecorder{}
	m.screens[screens.Services] = rec

	m, _ = send(t, m, screens.JumpMsg{ID: screens.Services})
	if m.active != screens.Services {
		t.Errorf("active = %v, want Services", m.active)
	}
	if rec.focused != "" {
		t.Errorf("focus = %q, want no focus for a plain module jump", rec.focused)
	}

	m, _ = send(t, m, screens.JumpMsg{
		ID:        screens.Logs,
		Attention: screens.AttentionFailedUnits,
	})
	if m.active != screens.Logs {
		t.Errorf("active = %v, want Logs even without the focus contract", m.active)
	}
}
