package screens

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// attentionDashboard returns a concrete dashboard for white-box
// attention tests: every source starts empty and the panel unloaded.
func attentionDashboard() *dashboard {
	return NewDashboard(collectors.New("/nonexistent-fixtures"), theme.Dark(), 0, NavKeys{}).(*dashboard)
}

// TestFailedUnitsFiltersToFailedServices pins the category contract:
// only .service units count (the Services screen's own listing) and the
// failed ones sort by name, case-insensitively, so the panel preview and
// the Services jump agree.
func TestFailedUnitsFiltersToFailedServices(t *testing.T) {
	units := []core.Service{
		{Name: "z.service", Active: "failed"},
		{Name: "a.service", Active: "failed"},
		{Name: "b.service", Active: "active"},
		{Name: "c.mount", Active: "failed"},
		{Name: "d.service", Active: "FAILED"},
	}

	got := failedUnits(units)
	want := []string{"a.service", "d.service", "z.service"}
	if len(got) != len(want) {
		t.Fatalf("failedUnits() returned %d units, want %d: %+v", len(got), len(want), got)
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Errorf("failedUnits()[%d] = %q, want %q", i, got[i].Name, name)
		}
	}
}

// TestFullFilesystemsThresholdAndOrder pins the 85% boundary and the
// attention order: at or above the raw collector percentage, fullest
// first, mount path as the tie-break.
func TestFullFilesystemsThresholdAndOrder(t *testing.T) {
	parts := []core.Partition{
		{Mount: "/", UsedPct: 85},
		{Mount: "/var", UsedPct: 92.4},
		{Mount: "/home", UsedPct: 84.9},
		{Mount: "/srv", UsedPct: 85},
	}

	got := fullFilesystems(parts)
	want := []string{"/var", "/", "/srv"}
	if len(got) != len(want) {
		t.Fatalf("fullFilesystems() returned %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i, mount := range want {
		if got[i].Mount != mount {
			t.Errorf("fullFilesystems()[%d] = %q, want %q", i, got[i].Mount, mount)
		}
	}
}

// TestRecentFailedAttemptsWindowOrderAndVerdict pins the 24 h window:
// successes and older failures are dropped, the newest failure leads,
// and the input order is not trusted.
func TestRecentFailedAttemptsWindowOrderAndVerdict(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	attempts := []core.SSHAttempt{
		{Time: now.Add(-3 * time.Hour), User: "admin", SourceIP: "b", Success: false},
		{Time: now.Add(-25 * time.Hour), User: "root", SourceIP: "old", Success: false},
		{Time: now.Add(-2 * time.Hour), User: "root", SourceIP: "ok", Success: true},
		{Time: now.Add(-1 * time.Hour), User: "root", SourceIP: "a", Success: false},
	}

	got := recentFailedAttempts(attempts, now)
	if len(got) != 2 {
		t.Fatalf("recentFailedAttempts() returned %d attempts, want 2: %+v", len(got), got)
	}
	if got[0].SourceIP != "a" || got[1].SourceIP != "b" {
		t.Errorf("recentFailedAttempts() order = %q, %q; want a, b", got[0].SourceIP, got[1].SourceIP)
	}
}

// TestAttentionItemsBuildsCategoryRows pins the panel's derivation:
// one row per category with the owning module and the load row
// informational (no jump).
func TestAttentionItemsBuildsCategoryRows(t *testing.T) {
	d := attentionDashboard()
	d.attention.units = []core.Service{
		{Name: "z.service", Active: "failed"},
		{Name: "a.service", Active: "failed"},
	}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}
	d.attention.failedAttempts = []core.SSHAttempt{
		{User: "root", SourceIP: "203.0.113.7"},
	}
	d.snap.CPU = core.CPUInfo{Cores: 2}
	d.snap.Load = core.LoadAvg{Load1: 3}

	items := d.attentionItems()
	if len(items) != 4 {
		t.Fatalf("attentionItems() returned %d rows, want 4: %+v", len(items), items)
	}

	cases := []struct {
		index      int
		title      string
		kind       AttentionKind
		target     ID
		selectable bool
	}{
		{0, "Failed units (2)", AttentionFailedUnits, Services, true},
		{1, "Filesystems ≥85% (1)", AttentionFilesystems, Storage, true},
		{2, "Load", "", 0, false},
		{3, "Failed SSH (1, 24h)", AttentionSSHAttempts, Users, true},
	}
	for _, tc := range cases {
		item := items[tc.index]
		if item.title != tc.title {
			t.Errorf("items[%d].title = %q, want %q", tc.index, item.title, tc.title)
		}
		if item.kind != tc.kind {
			t.Errorf("items[%d].kind = %q, want %q", tc.index, item.kind, tc.kind)
		}
		if item.target != tc.target {
			t.Errorf("items[%d].target = %v, want %v", tc.index, item.target, tc.target)
		}
		if item.selectable != tc.selectable {
			t.Errorf("items[%d].selectable = %v, want %v", tc.index, item.selectable, tc.selectable)
		}
	}

	if got := items[0].detail; got != "a.service, z.service" {
		t.Errorf("failed-units preview = %q, want the sorted unit names", got)
	}
	if got := items[1].detail; got != "/var 92%" {
		t.Errorf("filesystem preview = %q, want /var 92%%", got)
	}
	if got := items[2].detail; got != "1m 3.00 > 2 cores (150%)" {
		t.Errorf("load preview = %q", got)
	}
	if got := items[3].detail; got != "root@203.0.113.7" {
		t.Errorf("SSH preview = %q", got)
	}
}

// TestAttentionItemsPreviewsCapAtThree pins the bounded preview: three
// items then +N, so the strip stays compact on a busy host.
func TestAttentionItemsPreviewsCapAtThree(t *testing.T) {
	d := attentionDashboard()
	d.attention.units = []core.Service{
		{Name: "a.service", Active: "failed"},
		{Name: "b.service", Active: "failed"},
		{Name: "c.service", Active: "failed"},
		{Name: "d.service", Active: "failed"},
	}

	items := d.attentionItems()
	if len(items) != 1 {
		t.Fatalf("attentionItems() returned %d rows, want 1", len(items))
	}
	if got := items[0].detail; got != "a.service, b.service, c.service, +1" {
		t.Errorf("preview = %q, want three items and +1", got)
	}
}

// TestAttentionLoadRowOnlyAboveCapacity pins the load boundary: equal to
// the core count is capacity, not above it; a missing core count renders
// no row instead of dividing by zero.
func TestAttentionLoadRowOnlyAboveCapacity(t *testing.T) {
	cases := []struct {
		name  string
		cores int
		load1 float64
		want  bool
	}{
		{"equal to capacity", 4, 4, false},
		{"above capacity", 4, 4.01, true},
		{"unknown cores", 0, 10, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := attentionDashboard()
			d.snap.CPU = core.CPUInfo{Cores: tc.cores}
			d.snap.Load = core.LoadAvg{Load1: tc.load1}
			items := d.attentionItems()
			got := false
			for _, item := range items {
				if item.title == "Load" {
					got = true
				}
			}
			if got != tc.want {
				t.Errorf("load row present = %v, want %v (cores=%d load=%v)", got, tc.want, tc.cores, tc.load1)
			}
		})
	}
}

// TestAttentionCursorClamps pins the selection bounds: the cursor walks
// only the actionable rows and clamps when the category count shrinks.
func TestAttentionCursorClamps(t *testing.T) {
	d := attentionDashboard()
	d.attention.units = []core.Service{{Name: "a.service", Active: "failed"}}
	d.attention.filesystems = []core.Partition{{Mount: "/var", UsedPct: 92}}
	d.attention.cursor = 99
	d.clampAttentionCursor()
	if d.attention.cursor != 1 {
		t.Errorf("cursor = %d, want the last selectable row 1", d.attention.cursor)
	}

	d.attention.filesystems = nil
	d.clampAttentionCursor()
	if d.attention.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after the category shrank", d.attention.cursor)
	}
}

// TestApplyAttentionKeepsLastGoodPerSource pins the round bookkeeping:
// a good source replaces its listing and stamp, a failed source keeps
// the old listing and records the error, and the panel marks itself
// loaded even when every source failed.
func TestApplyAttentionKeepsLastGoodPerSource(t *testing.T) {
	d := attentionDashboard()
	d.Update(attentionDataMsg{
		units:          []core.Service{{Name: "a.service", Active: "failed"}},
		filesystems:    []core.Partition{{Mount: "/var", UsedPct: 92}},
		failedAttempts: []core.SSHAttempt{{SourceIP: "203.0.113.7"}},
		errs:           map[string]error{},
	})
	if !d.attention.loaded {
		t.Error("a round must mark the panel loaded")
	}
	if len(d.attention.units) != 1 || len(d.attention.filesystems) != 1 || len(d.attention.failedAttempts) != 1 {
		t.Fatalf("good round did not store every source: %+v", d.attention)
	}
	if d.attention.lastGood["units"].IsZero() {
		t.Error("a good units round must stamp its last-good time")
	}

	d.Update(attentionDataMsg{
		filesystems: []core.Partition{{Mount: "/home", UsedPct: 88}},
		errs:        map[string]error{"units": errors.New("boom")},
	})
	if len(d.attention.units) != 1 || d.attention.units[0].Name != "a.service" {
		t.Errorf("a failed units source must keep its last good listing: %+v", d.attention.units)
	}
	if d.attention.errs["units"] == nil {
		t.Error("a failed units source must record its error")
	}
	if len(d.attention.filesystems) != 1 || d.attention.filesystems[0].Mount != "/home" {
		t.Errorf("a good filesystems source must move to the new round: %+v", d.attention.filesystems)
	}
}

// TestCollectAttentionRoundReturnsAllSources pins the happy path: the
// three sources fill one message and the SSH listing is filtered to the
// recent failures.
func TestCollectAttentionRoundReturnsAllSources(t *testing.T) {
	now := time.Now()
	msg := collectAttentionRound(
		func() ([]core.Service, error) {
			return []core.Service{{Name: "a.service", Active: "failed"}}, nil
		},
		func() ([]core.Partition, error) {
			return []core.Partition{{Mount: "/var", UsedPct: 92}}, nil
		},
		func() ([]core.SSHAttempt, error) {
			return []core.SSHAttempt{
				{Time: now.Add(-time.Hour), SourceIP: "203.0.113.7", Success: false},
				{Time: now.Add(-48 * time.Hour), SourceIP: "old", Success: false},
				{Time: now.Add(-time.Minute), SourceIP: "ok", Success: true},
			}, nil
		},
		time.Second,
	)

	if len(msg.errs) != 0 {
		t.Fatalf("unexpected errors: %v", msg.errs)
	}
	if len(msg.units) != 1 || len(msg.filesystems) != 1 {
		t.Fatalf("units/filesystems not collected: %+v", msg)
	}
	if len(msg.failedAttempts) != 1 || msg.failedAttempts[0].SourceIP != "203.0.113.7" {
		t.Fatalf("attempts = %+v, want only the recent failure", msg.failedAttempts)
	}
}

// TestCollectAttentionRoundTimesOutBlockedSource pins the reported hang:
// one blocked source must not keep the whole panel on collecting. The
// completed sources ride back and the blocked one carries a timeout error.
func TestCollectAttentionRoundTimesOutBlockedSource(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	msg := collectAttentionRound(
		func() ([]core.Service, error) {
			return []core.Service{{Name: "a.service", Active: "failed"}}, nil
		},
		func() ([]core.Partition, error) {
			<-release
			return nil, nil
		},
		func() ([]core.SSHAttempt, error) {
			return []core.SSHAttempt{{Time: time.Now(), SourceIP: "203.0.113.7"}}, nil
		},
		20*time.Millisecond,
	)

	if len(msg.units) != 1 || len(msg.failedAttempts) != 1 {
		t.Fatalf("completed sources must ride back: %+v", msg)
	}
	err, failed := msg.errs[attentionSourceFilesystems]
	if !failed {
		t.Fatalf("blocked source must carry an error: %v", msg.errs)
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("blocked source error = %q, want a timeout", err)
	}
}

// TestCollectAttentionRoundPropagatesSourceError pins the normal error
// path: a failing source is reported while the other two still deliver.
func TestCollectAttentionRoundPropagatesSourceError(t *testing.T) {
	msg := collectAttentionRound(
		func() ([]core.Service, error) { return nil, errors.New("dbus went away") },
		func() ([]core.Partition, error) {
			return []core.Partition{{Mount: "/var", UsedPct: 92}}, nil
		},
		func() ([]core.SSHAttempt, error) { return nil, nil },
		time.Second,
	)

	if msg.errs[attentionSourceUnits] == nil {
		t.Fatal("the failing source must carry its error")
	}
	if len(msg.filesystems) != 1 {
		t.Errorf("the healthy source must still deliver: %+v", msg.filesystems)
	}
}
