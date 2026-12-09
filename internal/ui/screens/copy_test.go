package screens

import (
	"strings"
	"testing"
)

func TestDetailCopySendsRenderedText(t *testing.T) {
	var got string
	d := NewDetailWithCopier("Log entry · sshd.service", []string{
		"Time:  2026-12-05 12:00:00",
		"Unit:  sshd.service",
	}, func(text string) { got = text })

	d.View(80, 20)
	_, cmd, handled := d.UpdateKey(keyMsg("y"))
	if !handled || cmd == nil {
		t.Fatal("y must claim the copy and arm the feedback timer")
	}
	for _, want := range []string{"Log entry · sshd.service", "Time:", "Unit:"} {
		if !strings.Contains(got, want) {
			t.Errorf("copied text missing %q:\n%s", want, got)
		}
	}
	if view := d.View(80, 20); !strings.Contains(view, "copied") {
		t.Errorf("copy must render transient feedback:\n%s", view)
	}

	d.Update(copyClearMsg{seq: d.copy.seq})
	if view := d.View(80, 20); strings.Contains(view, "copied") {
		t.Errorf("the feedback must clear after its timer:\n%s", view)
	}
}

func TestDetailCopyKeepsContentVisible(t *testing.T) {
	d := NewDetailWithCopier("Process 42", []string{"pid 42", "name kthreadd"}, func(string) {})
	d.View(40, 10)
	d.UpdateKey(keyMsg("y"))

	view := d.View(40, 10)
	for _, want := range []string{"pid 42", "name kthreadd", "copied"} {
		if !strings.Contains(view, want) {
			t.Errorf("copy feedback must not hide %q:\n%s", want, view)
		}
	}
}

func TestDetailCopyStatusKeepsFullContentReachable(t *testing.T) {
	lines := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}
	d := NewDetailWithCopier("T", lines, func(string) {})
	d.View(40, 10)
	d.UpdateKey(keyMsg("y"))

	view := d.View(40, 10)
	for _, want := range []string{"lines 1-9 of 10", "copied"} {
		if !strings.Contains(view, want) {
			t.Errorf("copy status missing %q:\n%s", want, view)
		}
	}
	d.UpdateKey(keyMsg("end"))
	if view := d.View(40, 10); !strings.Contains(view, "10") {
		t.Errorf("the last line must remain reachable after the status row:\n%s", view)
	}
}

func TestLogsCopySelectedEntry(t *testing.T) {
	fake := &fakeJournal{tail: logFixture, tailCursor: "c3"}
	s := newLogsScreen(t, fake)
	var got string
	s.setCopier(func(text string) { got = text })
	s.selected = 1

	_, cmd, handled := s.UpdateKey(keyMsg("y"))
	if !handled || cmd == nil {
		t.Fatal("y must claim the copy and arm the feedback timer")
	}
	if got != s.plain[1] {
		t.Errorf("copied text = %q, want %q", got, s.plain[1])
	}
	if view := s.View(100, 20); !strings.Contains(view, "copied") {
		t.Errorf("copy must render transient feedback:\n%s", view)
	}

	s.Update(copyClearMsg{seq: s.copy.seq})
	if view := s.View(100, 20); strings.Contains(view, "copied") {
		t.Errorf("the feedback must clear after its timer:\n%s", view)
	}
}

func TestLogsCopyEmptySelectionIsNoop(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{})
	called := false
	s.setCopier(func(string) { called = true })

	if cmd := s.copySelected(); cmd != nil {
		t.Error("an empty listing must not arm copy feedback")
	}
	if called {
		t.Error("an empty listing must not call the copier")
	}
	if view := s.View(80, 20); strings.Contains(view, "copied") {
		t.Errorf("an empty listing must not show copy feedback:\n%s", view)
	}
}

func TestLogsCopyKeyIsConfigurable(t *testing.T) {
	s := newLogsScreenWith(t, &fakeJournal{tail: logFixture, tailCursor: "c3"},
		map[string]string{"copy": "c"})
	s.setCopier(func(string) {})

	if _, _, handled := s.UpdateKey(keyMsg("y")); handled {
		t.Error("y must fall through once copy is rebound")
	}
	if _, _, handled := s.UpdateKey(keyMsg("c")); !handled {
		t.Error("the rebound copy key must be claimed")
	}
}
