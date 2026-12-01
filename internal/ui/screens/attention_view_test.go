package screens

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/core"
)

// TestAttentionBlockRendersCategoryRows pins the visible strip: a
// selection marker on the first actionable row, the four categories in
// order, and the load row without a marker.
func TestAttentionBlockRendersCategoryRows(t *testing.T) {
	d := attentionDashboard()
	d.attention.loaded = true
	d.attention.units = []core.Service{
		{Name: "nginx.service", Active: "failed"},
		{Name: "dbus.service", Active: "failed"},
	}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}
	d.attention.failedAttempts = []core.SSHAttempt{
		{User: "root", SourceIP: "203.0.113.7"},
		{User: "root", SourceIP: "198.51.100.2"},
	}
	d.snap.CPU = core.CPUInfo{Cores: 2}
	d.snap.Load = core.LoadAvg{Load1: 3}

	view := d.View(100, 40)
	for _, want := range []string{
		"Attention",
		"▸ Failed units (2)",
		"dbus.service, nginx.service",
		"Filesystems ≥85% (1)",
		"/var 92%",
		"Load",
		"1m 3.00 > 2 cores (150%)",
		"Failed SSH (2, 24h)",
		"root@203.0.113.7, root@198.51.100.2",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("attention panel is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "all clear") {
		t.Errorf("a panel with rows must not render the all-clear state:\n%s", view)
	}
}

// TestAttentionBlockStates pins the quiet states: collecting before the
// first round, all clear on a healthy round, and no false all-clear when
// a source failed.
func TestAttentionBlockStates(t *testing.T) {
	t.Run("collecting", func(t *testing.T) {
		d := attentionDashboard()
		view := d.View(100, 40)
		if !strings.Contains(view, "Attention") || !strings.Contains(view, "collecting...") {
			t.Errorf("first round must render the collecting state:\n%s", view)
		}
	})

	t.Run("all clear", func(t *testing.T) {
		d := attentionDashboard()
		d.attention.loaded = true
		view := d.View(100, 40)
		if !strings.Contains(view, "Attention") || !strings.Contains(view, "all clear") {
			t.Errorf("a healthy round must render all clear:\n%s", view)
		}
	})

	t.Run("source failed without data", func(t *testing.T) {
		d := attentionDashboard()
		d.attention.loaded = true
		d.attention.errs["units"] = errors.New("dbus went away")
		view := d.View(100, 40)
		if !strings.Contains(view, "units n/a (dbus went away)") {
			t.Errorf("failed source must name its error:\n%s", view)
		}
		if strings.Contains(view, "all clear") {
			t.Errorf("a failed source must not claim all clear:\n%s", view)
		}
	})
}

// TestAttentionBlockErrorKeepsLastGood pins §5 for the panel: a failed
// source keeps its last good rows and its error travels with the age of
// the data still on screen, while a healthy source renders fresh.
func TestAttentionBlockErrorKeepsLastGood(t *testing.T) {
	d := attentionDashboard()
	d.attention.loaded = true
	d.attention.units = []core.Service{{Name: "a.service", Active: "failed"}}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}
	d.attention.errs["units"] = errors.New("boom")
	d.attention.lastGood["units"] = time.Now().Add(-45 * time.Second)
	d.attention.lastGood["filesystems"] = time.Now()

	view := d.View(100, 40)
	for _, want := range []string{"units n/a (boom)", "stale 45s", "a.service", "/var 92%"} {
		if !strings.Contains(view, want) {
			t.Errorf("keeps-last-good panel is missing %q:\n%s", want, view)
		}
	}
}

// TestAttentionFirstRoundErrorHasNoStaleNote pins the no-last-good case:
// a source that failed before any good round renders its error alone.
func TestAttentionFirstRoundErrorHasNoStaleNote(t *testing.T) {
	d := attentionDashboard()
	d.attention.loaded = true
	d.attention.errs["units"] = errors.New("boom")

	view := d.View(100, 40)
	if !strings.Contains(view, "units n/a (boom)") {
		t.Errorf("failed source must render its error:\n%s", view)
	}
	if strings.Contains(view, "stale") {
		t.Errorf("a source with no last good round must not claim a stale age:\n%s", view)
	}
}

// TestAttentionBlockRendersLoadRowWhenSlowSourcesFail pins the degraded
// error state: when every slow source failed on the first round, the
// panel must still render the live load row instead of hiding it behind
// the error note.
func TestAttentionBlockRendersLoadRowWhenSlowSourcesFail(t *testing.T) {
	d := attentionDashboard()
	d.attention.loaded = true
	d.attention.errs[attentionSourceUnits] = errors.New("timed out after 10s")
	d.snap.CPU = core.CPUInfo{Cores: 2}
	d.snap.Load = core.LoadAvg{Load1: 3}

	view := strings.Join(d.attentionBlock(100), "\n")
	for _, want := range []string{
		"units n/a (timed out after 10s)",
		"Load",
		"1m 3.00 > 2 cores (150%)",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("degraded panel is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "collecting...") {
		t.Errorf("a loaded round must not render the collecting state:\n%s", view)
	}
}
