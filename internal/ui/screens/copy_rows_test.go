package screens

import (
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// copyClock pins the copy payload tests to deterministic timestamps.
var copyClock = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// TestCopyTextPayloadsSingleView pins the single-view table payloads: one
// line, tab-separated cells in the table's column order, full model values
// with no display padding or ellipsis clipping.
func TestCopyTextPayloadsSingleView(t *testing.T) {
	proc := core.Process{
		PID: 42, Name: "nginx", User: "www-data", RSS: 1536,
		StartTime: copyClock.Add(-time.Hour), CpuPct: 12.34,
	}
	if got, want := processCopyText(proc, copyClock),
		"12.3\t1.5 KiB\twww-data\t11:00\t42\tnginx"; got != want {
		t.Errorf("processCopyText = %q, want %q", got, want)
	}

	unit := core.Service{
		Name: "mysql.service", Active: "failed", Sub: "exit-code",
		FileState: "enabled", Description: "MySQL database",
	}
	if got, want := serviceCopyText(unit),
		"mysql.service\tfailed\texit-code\tenabled\tMySQL database"; got != want {
		t.Errorf("serviceCopyText = %q, want %q", got, want)
	}

	if got, want := containerCopyText(core.Container{
		Name: "web", State: "running", Image: "nginx:1.27",
		Created: copyClock.Add(-90 * time.Minute),
	}, copyClock), "web\trunning\tnginx:1.27\t1h 30m"; got != want {
		t.Errorf("containerCopyText = %q, want %q", got, want)
	}
	if got, want := containerCopyText(core.Container{
		Name: "Cache", State: "exited", Image: "redis:7",
		Created: copyClock.Add(-48 * time.Hour),
	}, copyClock), "Cache\texited\tredis:7\t—"; got != want {
		t.Errorf("exited containerCopyText = %q, want %q", got, want)
	}
}

func TestTableCopySelectedRowSingleView(t *testing.T) {
	t.Run("processes", func(t *testing.T) {
		p, _ := newFixtureScreen(t)
		var got string
		p.setCopier(func(text string) { got = text })
		p.table.SetCursor(0)
		if _, cmd, handled := p.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("y must claim the copy and arm feedback")
		}
		if want := processCopyText(p.view[0], p.now()); got != want {
			t.Errorf("copied = %q, want %q", got, want)
		}
		if view := p.View(100, 24); !strings.Contains(view, "copied") {
			t.Errorf("copy must render transient feedback:\n%s", view)
		}
	})

	t.Run("services", func(t *testing.T) {
		s := newServicesScreen(t, &fakeLister{units: unitFixture}, &fakeManager{})
		var got string
		s.setCopier(func(text string) { got = text })
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("y must claim the copy and arm feedback")
		}
		if want := serviceCopyText(s.view[0]); got != want {
			t.Errorf("copied = %q, want %q", got, want)
		}
		if view := s.View(100, 24); !strings.Contains(view, "copied") {
			t.Errorf("copy must render transient feedback:\n%s", view)
		}
	})

	t.Run("containers", func(t *testing.T) {
		s := newContainersScreen(t, &fakeContainerLister{list: containerRound})
		var got string
		s.setCopier(func(text string) { got = text })
		s.table.SetCursor(0)
		if _, cmd, handled := s.UpdateKey(keyMsg("y")); !handled || cmd == nil {
			t.Fatal("y must claim the copy")
		}
		if want := containerCopyText(s.view[0], s.now()); got != want {
			t.Errorf("copied = %q, want %q", got, want)
		}
		if view := s.View(100, 24); !strings.Contains(view, "copied") {
			t.Errorf("copy must render transient feedback:\n%s", view)
		}
	})
}

// TestSingleViewCopyEmptySelectionIsNoop proves the single-view table
// screens treat an empty listing as a no-op: no copier call and no
// feedback timer.
func TestSingleViewCopyEmptySelectionIsNoop(t *testing.T) {
	cases := []struct {
		name string
		copy func(copier Copier) bool
	}{
		{"processes", func(c Copier) bool {
			s := &processes{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
		{"services", func(c Copier) bool {
			s := &services{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
		{"containers", func(c Copier) bool {
			s := &containers{}
			s.setCopier(c)
			return s.copySelected() != nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			if tc.copy(func(string) { called = true }) {
				t.Error("an empty listing must not arm copy feedback")
			}
			if called {
				t.Error("an empty listing must not call the copier")
			}
		})
	}
}

func TestProcessesCopyKeyIsConfigurable(t *testing.T) {
	p, _ := newFixtureScreenWith(t, map[string]string{"copy": "c"})
	p.setCopier(func(string) {})

	if _, _, handled := p.UpdateKey(keyMsg("y")); handled {
		t.Error("y must fall through once copy is rebound")
	}
	if _, _, handled := p.UpdateKey(keyMsg("c")); !handled {
		t.Error("the rebound copy key must be claimed")
	}
}
