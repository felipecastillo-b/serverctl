package screens

import (
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// attentionRowsDashboard builds a dashboard with all three actionable
// categories populated, so selection and jump tests walk the real set.
func attentionRowsDashboard() *dashboard {
	d := attentionDashboard()
	d.attention.loaded = true
	d.attention.units = []core.Service{{Name: "a.service", Active: "failed"}}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}
	d.attention.failedAttempts = []core.SSHAttempt{{User: "root", SourceIP: "203.0.113.7"}}
	return d
}

func attentionKeyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// TestAttentionSelectionKeysAndJump pins the keyboard contract: down and
// up clamp over the actionable rows only, and enter emits the jump for
// the selected category.
func TestAttentionSelectionKeysAndJump(t *testing.T) {
	d := attentionRowsDashboard()
	down := tea.KeyMsg{Type: tea.KeyDown}
	up := tea.KeyMsg{Type: tea.KeyUp}

	if _, _, handled := d.UpdateKey(down); !handled {
		t.Fatal("down must be claimed while the panel is actionable")
	}
	if d.attention.cursor != 1 {
		t.Fatalf("cursor after down = %d, want 1", d.attention.cursor)
	}
	d.UpdateKey(down)
	d.UpdateKey(down) // clamped at the last selectable row
	if d.attention.cursor != 2 {
		t.Fatalf("cursor after two more downs = %d, want the last row 2", d.attention.cursor)
	}
	d.UpdateKey(up)
	if d.attention.cursor != 1 {
		t.Fatalf("cursor after up = %d, want 1", d.attention.cursor)
	}

	_, cmd, handled := d.UpdateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if !handled {
		t.Fatal("enter must be claimed while the panel is actionable")
	}
	if cmd == nil {
		t.Fatal("enter on an actionable row must return a jump command")
	}
	msg, ok := cmd().(JumpMsg)
	if !ok {
		t.Fatalf("enter produced %T, want JumpMsg", cmd())
	}
	if msg.ID != Storage || msg.Attention != AttentionFilesystems {
		t.Errorf("jump = %+v, want Storage/filesystems", msg)
	}
}

// TestAttentionJAndKKeysMoveSelection pins the default vim aliases that
// the global up/down bindings carry.
func TestAttentionJAndKKeysMoveSelection(t *testing.T) {
	d := attentionRowsDashboard()
	if _, _, handled := d.UpdateKey(attentionKeyRunes("j")); !handled {
		t.Fatal("j must be claimed as the default down binding")
	}
	if d.attention.cursor != 1 {
		t.Errorf("cursor after j = %d, want 1", d.attention.cursor)
	}
	if _, _, handled := d.UpdateKey(attentionKeyRunes("k")); !handled {
		t.Fatal("k must be claimed as the default up binding")
	}
	if d.attention.cursor != 0 {
		t.Errorf("cursor after k = %d, want 0", d.attention.cursor)
	}
}

// TestAttentionKeysFallThroughWhenClear pins the healthy-dashboard
// behavior: with no actionable row the sidebar keeps up/down/enter.
func TestAttentionKeysFallThroughWhenClear(t *testing.T) {
	d := attentionDashboard()
	for _, msg := range []tea.KeyMsg{
		{Type: tea.KeyDown},
		{Type: tea.KeyUp},
		{Type: tea.KeyEnter},
		attentionKeyRunes("j"),
		attentionKeyRunes("enter"),
	} {
		if _, _, handled := d.UpdateKey(msg); handled {
			t.Errorf("key %q must fall through on a clear panel", msg.String())
		}
	}
}

// TestAttentionKeysHonorConfiguredBindings pins the user-override path:
// the panel matches the resolved global bindings, not hardcoded keys.
func TestAttentionKeysHonorConfiguredBindings(t *testing.T) {
	d := NewDashboard(collectors.New("/nonexistent-fixtures"), theme.Dark(), 0, NavKeys{
		Up:     key.NewBinding(key.WithKeys("w")),
		Down:   key.NewBinding(key.WithKeys("s")),
		Select: key.NewBinding(key.WithKeys("g")),
	}).(*dashboard)
	d.attention.loaded = true
	d.attention.units = []core.Service{{Name: "a.service", Active: "failed"}}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}

	if _, _, handled := d.UpdateKey(attentionKeyRunes("j")); handled {
		t.Error("the default down key must not be claimed when down is overridden to s")
	}
	if _, _, handled := d.UpdateKey(attentionKeyRunes("s")); !handled {
		t.Fatal("the overridden down key must be claimed")
	}
	if d.attention.cursor != 1 {
		t.Errorf("cursor after the overridden down = %d, want 1", d.attention.cursor)
	}
	_, cmd, handled := d.UpdateKey(attentionKeyRunes("g"))
	if !handled || cmd == nil {
		t.Fatal("the overridden select key must emit a jump")
	}
	if msg, ok := cmd().(JumpMsg); !ok || msg.ID != Storage {
		t.Errorf("overridden select produced %#v, want the Storage jump", cmd())
	}
}

// TestAttentionMouseSelectsAndScrolls pins mouse parity: a left press
// selects the clicked row, the wheel moves one row per notch and clamps,
// and events outside the panel fall through.
func TestAttentionMouseSelectsAndScrolls(t *testing.T) {
	d := attentionRowsDashboard()
	d.View(100, 40)
	if len(d.attention.rowY) != 3 {
		t.Fatalf("rendered %d actionable rows, want 3", len(d.attention.rowY))
	}

	click := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 10, Y: d.attention.rowY[1]}
	if _, _, handled := d.UpdateMouse(click); !handled {
		t.Fatal("a left press on an actionable row must be claimed")
	}
	if d.attention.cursor != 1 {
		t.Errorf("cursor after click = %d, want 1", d.attention.cursor)
	}

	wheelDown := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 10, Y: d.attention.topY}
	d.UpdateMouse(wheelDown)
	d.UpdateMouse(wheelDown) // clamped
	if d.attention.cursor != 2 {
		t.Errorf("cursor after two wheel-downs = %d, want the last row 2", d.attention.cursor)
	}
	wheelUp := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp, X: 10, Y: d.attention.topY}
	d.UpdateMouse(wheelUp)
	if d.attention.cursor != 1 {
		t.Errorf("cursor after wheel-up = %d, want 1", d.attention.cursor)
	}

	outside := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 10, Y: d.attention.bottomY + 5}
	if _, _, handled := d.UpdateMouse(outside); handled {
		t.Error("a wheel event outside the panel must fall through")
	}
	sidebar := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: -1, Y: d.attention.rowY[0]}
	if _, _, handled := d.UpdateMouse(sidebar); handled {
		t.Error("an event over the sidebar must fall through")
	}
}

// TestAttentionMouseFallsThroughWhenClear pins the clear-panel case:
// the dashboard claims no mouse event, so the sidebar keeps its wheel.
func TestAttentionMouseFallsThroughWhenClear(t *testing.T) {
	d := attentionDashboard()
	d.View(100, 40)
	event := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: 10, Y: 1}
	if _, _, handled := d.UpdateMouse(event); handled {
		t.Error("a clear panel must not claim mouse events")
	}
}

// TestAttentionHintsOnlyWhenActionable pins the help overlay contract:
// the selection bindings appear only while there is something to select.
func TestAttentionHintsOnlyWhenActionable(t *testing.T) {
	d := attentionRowsDashboard()
	hints := d.Hints()
	if len(hints) != 3 {
		t.Fatalf("Hints() returned %d bindings, want 3", len(hints))
	}
	for i, want := range []string{"attention up", "attention down", "jump to module"} {
		if got := hints[i].Help().Desc; got != want {
			t.Errorf("hints[%d] = %q, want %q", i, got, want)
		}
	}

	if got := attentionDashboard().Hints(); got != nil {
		t.Errorf("a clear panel must not list attention hints: %v", got)
	}
}
