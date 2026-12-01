package screens

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// detailLines builds n numbered body lines, one per logical detail line.
func detailLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d", i+1)
	}
	return lines
}

// firstDetailRow returns the first rendered row of a detail view.
func firstDetailRow(view string) string {
	return strings.SplitN(view, "\n", 2)[0]
}

// scrollKey sends one key to d and returns the updated detail.
func scrollKey(t *testing.T, d *Detail, key tea.KeyMsg) *Detail {
	t.Helper()
	updated, _, handled := d.UpdateKey(key)
	if !handled {
		t.Fatalf("key %v must be claimed by a scrollable detail", key)
	}
	next, ok := updated.(*Detail)
	if !ok {
		t.Fatalf("UpdateKey returned %T, want *Detail", updated)
	}
	return next
}

// TestDetailScrollsWithKeyboard pins the keyboard contract of a detail
// taller than its pane: arrows move one line, pages move a viewport page,
// ctrl+u/d move half a page, and home/end jump to the ends. The overflow
// status line names the visible window.
func TestDetailScrollsWithKeyboard(t *testing.T) {
	d := NewDetail("Log entry", detailLines(40))

	view := d.View(20, 5)
	if got := firstDetailRow(view); got != "line 01" {
		t.Fatalf("first row = %q, want line 01", got)
	}
	if !strings.Contains(view, "lines 1-4 of 40") {
		t.Fatalf("overflow status must name the window 1-4 of 40:\n%s", view)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyDown})
	view = d.View(20, 5)
	if got := firstDetailRow(view); got != "line 02" {
		t.Errorf("down must move one line, first row = %q", got)
	}
	if !strings.Contains(view, "lines 2-5 of 40") {
		t.Errorf("status after down must name 2-5 of 40:\n%s", view)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyPgDown})
	view = d.View(20, 5)
	if got := firstDetailRow(view); got != "line 06" {
		t.Errorf("pgdown must move one page of 4 rows, first row = %q", got)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyCtrlD})
	view = d.View(20, 5)
	if got := firstDetailRow(view); got != "line 08" {
		t.Errorf("ctrl+d must move half a page of 2 rows, first row = %q", got)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyEnd})
	view = d.View(20, 5)
	if got := firstDetailRow(view); got != "line 37" {
		t.Errorf("end must land on the last window, first row = %q", got)
	}
	if !strings.Contains(view, "lines 37-40 of 40") {
		t.Errorf("status at the end must name 37-40 of 40:\n%s", view)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyHome})
	if got := firstDetailRow(d.View(20, 5)); got != "line 01" {
		t.Errorf("home must return to the first line, got %q", got)
	}
}

// TestDetailScrollClampsAtBothEnds keeps the window inside the content:
// scrolling past either end is a no-op, never a blank pane.
func TestDetailScrollClampsAtBothEnds(t *testing.T) {
	d := NewDetail("Log entry", detailLines(10))

	d.View(20, 5)
	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyUp})
	if got := firstDetailRow(d.View(20, 5)); got != "line 01" {
		t.Errorf("up at the top must stay at line 01, got %q", got)
	}

	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyEnd})
	for range 3 {
		d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyDown})
	}
	view := d.View(20, 5)
	if got := firstDetailRow(view); got != "line 07" {
		t.Errorf("down past the end must clamp at line 07, got %q", got)
	}
	if !strings.Contains(view, "lines 7-10 of 10") {
		t.Errorf("clamped status must name 7-10 of 10:\n%s", view)
	}
}

// TestDetailWheelScrollsOneLine adds the mouse path: one notch moves one
// row, negative coordinates belong to the shell, and the status row does
// not swallow the wheel.
func TestDetailWheelScrollsOneLine(t *testing.T) {
	d := NewDetail("Log entry", detailLines(40))
	d.View(20, 5)

	updated, _, handled := d.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 1, 0))
	if !handled {
		t.Fatal("the wheel inside the detail pane must be claimed")
	}
	d = updated.(*Detail)
	if got := firstDetailRow(d.View(20, 5)); got != "line 02" {
		t.Errorf("one wheel notch must move one row, first row = %q", got)
	}

	updated, _, handled = d.UpdateMouse(mousePress(tea.MouseButtonWheelUp, 1, 0))
	if !handled {
		t.Fatal("the wheel up must be claimed")
	}
	d = updated.(*Detail)
	if got := firstDetailRow(d.View(20, 5)); got != "line 01" {
		t.Errorf("wheel up must return one row, first row = %q", got)
	}

	if _, _, handled := d.UpdateMouse(mousePress(tea.MouseButtonWheelDown, -3, 0)); handled {
		t.Error("an event over the sidebar must fall through to the shell")
	}
	if _, _, handled := d.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 1, 5)); handled {
		t.Error("the status row must not claim the wheel")
	}
}

// TestDetailShortContentKeepsTheOldRender protects the pre-P2 rendering:
// content that fits renders every line and no status line.
func TestDetailShortContentKeepsTheOldRender(t *testing.T) {
	d := NewDetail("Process 42", []string{"pid 42", "name kthreadd"})

	view := d.View(40, 10)
	if strings.Contains(view, " of ") {
		t.Errorf("short content must render no overflow status:\n%s", view)
	}
	if got := strings.Count(view, "\n"); got != 1 {
		t.Errorf("short content rendered %d newlines, want 1:\n%s", got, view)
	}
}

// TestDetailHintsListScrollKeys exposes the scroll bindings to the help
// overlay, mirroring the logs screen's navigation hints.
func TestDetailHintsListScrollKeys(t *testing.T) {
	d := NewDetail("Log entry", detailLines(40))

	want := []string{"scroll", "page", "half page", "first/last"}
	got := make(map[string]bool, len(d.Hints()))
	for _, b := range d.Hints() {
		got[b.Help().Desc] = true
	}
	for _, desc := range want {
		if !got[desc] {
			t.Errorf("detail hints missing %q: %v", desc, got)
		}
	}
}

// TestDetailResizeKeepsTheWindowValid re-wraps on resize and clamps an
// offset that no longer exists, so a wider terminal never renders a blank
// pane or an out-of-range window.
func TestDetailResizeKeepsTheWindowValid(t *testing.T) {
	d := NewDetail("Log entry", []string{strings.Repeat("word ", 40)})
	d.View(10, 5)
	d = scrollKey(t, d, tea.KeyMsg{Type: tea.KeyEnd})

	wide := d.View(200, 5)
	if strings.Contains(wide, "lines ") {
		t.Fatalf("content that fits after a resize must drop the status line:\n%s", wide)
	}
	if strings.TrimSpace(firstDetailRow(wide)) == "" {
		t.Error("resized view must not start on an empty row")
	}

	narrow := d.View(30, 2)
	rows := strings.Split(narrow, "\n")
	if len(rows) != 2 {
		t.Fatalf("narrow resize rendered %d rows, want 2:\n%s", len(rows), narrow)
	}
	if strings.TrimSpace(rows[0]) == "" {
		t.Error("narrow resize must not render a blank window")
	}
	if !strings.Contains(rows[1], "lines ") {
		t.Errorf("narrow resize must restore the overflow status:\n%s", narrow)
	}
}
