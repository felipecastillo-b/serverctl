package screens

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// fakeStorageLister serves static listings (or per-list errors) instead
// of reading /proc, /sys and statfs.
type fakeStorageLister struct {
	filesystems []core.Partition
	disks       []core.Disk
	fsErr       error
	diskErr     error
	fsCalls     int
	diskCalls   int
}

func (f *fakeStorageLister) Filesystems() ([]core.Partition, error) {
	f.fsCalls++
	return f.filesystems, f.fsErr
}

func (f *fakeStorageLister) Disks() ([]core.Disk, error) {
	f.diskCalls++
	return f.disks, f.diskErr
}

// Compile-time proof that the fake satisfies the m5a port, exactly
// like collectors.System does.
var _ core.StorageLister = (*fakeStorageLister)(nil)

// fsFixture mixes a danger-threshold boot partition, a
// secondary-threshold /home, a plain root and a zero-usage tmpfs so
// the use% sort ladder and the color thresholds have real rows.
var fsFixture = []core.Partition{
	{Device: "/dev/sda2", Mount: "/", FSType: "ext4", Total: 100 << 30, Used: 20 << 30, Avail: 80 << 30, UsedPct: 20.0},
	{Device: "/dev/sda3", Mount: "/home", FSType: "btrfs", Total: 500 << 30, Used: 400 << 30, Avail: 100 << 30, UsedPct: 80.0},
	{Device: "/dev/sda1", Mount: "/boot", FSType: "vfat", Total: 1 << 30, Used: 990 << 20, Avail: 10 << 20, UsedPct: 99.0},
	{Device: "tmpfs", Mount: "/run", FSType: "tmpfs", Total: 4 << 30, Used: 0, Avail: 4 << 30, UsedPct: 0},
}

// diskFixture mirrors the collector fixture shapes: a SCSI disk with
// partitions and a model, a digit-named NVMe with its p-partition,
// and a model-less virtual device.
var diskFixture = []core.Disk{
	{Name: "sda", Model: "WDC WDS240G2G0A-", SizeBytes: 240 << 30,
		Partitions: []core.Partition{{Device: "sda1"}, {Device: "sda2"}},
		Reads:      61736, Writes: 88433},
	{Name: "zram0", SizeBytes: 4 << 30, Reads: 75, Writes: 1},
	{Name: "nvme0n1", Model: "Samsung SSD 970 EVO Plus 500GB", SizeBytes: 500 << 30,
		Partitions: []core.Partition{{Device: "nvme0n1p1"}},
		Reads:      20485760, Writes: 15693248},
}

// newStorageScreen builds the storage screen over the given fake and
// drives the first collection round synchronously. Init batches
// [collect, tick] and that batch is lazy — executing it only yields
// the legs — so the fixture runs the collect leg; the 30 s timer leg
// stays runtime territory, driving it here would stall the test.
func newStorageScreen(t *testing.T, lister *fakeStorageLister) *storage {
	t.Helper()
	return newStorageScreenWith(t, lister, nil)
}

// newStorageScreenWith is newStorageScreen with explicit screen_keys
// overrides.
func newStorageScreenWith(t *testing.T, lister *fakeStorageLister,
	overrides map[string]string) *storage {
	t.Helper()
	s := newStorage(lister, theme.Dark(), defaultStorageInterval, overrides)
	cmd := s.Init()
	if cmd == nil {
		t.Fatal("Init must collect and start the cadence")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("Init must batch collect and the cadence tick, got %T len %d", batch, len(batch))
	}
	updated, _ := s.Update(batch[0]())
	s, ok = updated.(*storage)
	if !ok {
		t.Fatalf("Update returned %T", updated)
	}
	if !s.fsLoaded || !s.disksLoaded || s.fsErr != nil || s.diskErr != nil {
		t.Fatalf("fixture collection: fsLoaded=%v fsErr=%v disksLoaded=%v diskErr=%v",
			s.fsLoaded, s.fsErr, s.disksLoaded, s.diskErr)
	}
	return s
}

// fsMounts lists the mount points of the filesystems view in table
// order.
func fsMounts(parts []core.Partition) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.Mount
	}
	return out
}

// diskNames lists the disk names of the disks view in table order.
func diskNames(disks []core.Disk) []string {
	out := make([]string, len(disks))
	for i, d := range disks {
		out[i] = d.Name
	}
	return out
}

func TestStorageRendersFilesystemsView(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	view := s.View(100, 24)
	for _, want := range []string{
		"DEVICE", "MOUNT", "FSTYPE", "SIZE", "USED", "AVAIL", "USE%",
		"/dev/sda2", "/home", "btrfs", "100.0 GiB", "400.0 GiB", "99%",
		"4 filesystems · sort use ↓",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
	// The disks half of the round stays out of this view's table.
	for _, banned := range []string{"READS", "nvme0n1", "WDC"} {
		if strings.Contains(view, banned) {
			t.Errorf("filesystems view must not show disk data %q:\n%s", banned, view)
		}
	}
}

func TestStorageDisksViewToggle(t *testing.T) {
	lister := &fakeStorageLister{filesystems: fsFixture, disks: diskFixture}
	s := newStorageScreen(t, lister)
	if lister.fsCalls != 1 || lister.diskCalls != 1 {
		t.Fatalf("one round must collect both lists once, got fs=%d disk=%d",
			lister.fsCalls, lister.diskCalls)
	}

	updated, _, handled := s.UpdateKey(keyMsg("d"))
	s = updated.(*storage)
	if !handled || s.view != storageDisks {
		t.Fatal("'d' must toggle to the disks view")
	}
	// The toggle re-renders the round's other half: no new collection.
	if lister.fsCalls != 1 || lister.diskCalls != 1 {
		t.Fatalf("toggle must not re-collect, got fs=%d disk=%d", lister.fsCalls, lister.diskCalls)
	}
	view := s.View(100, 24)
	for _, want := range []string{
		"NAME", "MODEL", "SIZE", "PARTS", "READS", "WRITES",
		"sda", "WDC WDS240G2G0A-", "zram0", "2", "61736", "88433",
		"3 disks · sort name ↑",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("disks view missing %q:\n%s", want, view)
		}
	}

	// And back: the filesystems reappear, still without re-collecting.
	updated, _, handled = s.UpdateKey(keyMsg("d"))
	s = updated.(*storage)
	if !handled || s.view != storageFilesystems {
		t.Fatal("'d' must toggle back to the filesystems view")
	}
	if !strings.Contains(s.View(100, 24), "4 filesystems · sort use ↓") {
		t.Errorf("toggle back must re-render the filesystems:\n%s", s.View(100, 24))
	}
	if lister.fsCalls != 1 || lister.diskCalls != 1 {
		t.Fatalf("round-tripping the toggle must not re-collect, got fs=%d disk=%d",
			lister.fsCalls, lister.diskCalls)
	}
}

// TestStorageUsePctColorThresholds pins the aligned usage policy: the
// same Success/Warning/Danger ladder as the dashboard's bars
// (renderBar, dashboard.go) — one usage-color language across screens.
func TestStorageUsePctColorThresholds(t *testing.T) {
	th := theme.Dark()
	tests := []struct {
		name string
		pct  float64
		want lipgloss.Color
	}{
		{"zero is success", 0, th.Success},
		{"healthy is success", 45, th.Success},
		{"warning at 70", 70, th.Warning},
		{"just below warning stays success", 69.9, th.Success},
		{"just below danger stays warning", 89.9, th.Warning},
		{"danger at 90", 90, th.Danger},
		{"full is danger", 100, th.Danger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usePctColor(tt.pct, th); got != tt.want {
				t.Errorf("usePctColor(%v) = %v, want %v", tt.pct, got, tt.want)
			}
		})
	}
}

// TestStorageUsePctCellRendersDfInteger pins df's display convention:
// the raw percentage rounded UP to the next integer (coreutils df.c),
// 0 staying 0 — 44.85 renders as "45%", 99.9 as "100%" — and that the
// cell handed to the table widget stays plain text (styled cells are
// corrupted by bubbles/table's truncation; paintUsePct colors the
// rendered line instead).
func TestStorageUsePctCellRendersDfInteger(t *testing.T) {
	tests := []struct {
		pct  float64
		want string
	}{
		{0, "0%"},
		{44.854, "45%"},
		{99.9, "100%"},
		{80.0, "80%"},
	}
	for _, tt := range tests {
		if cell := usePctCell(tt.pct); !strings.Contains(cell, tt.want) {
			t.Errorf("usePctCell(%v) = %q, want it to display %q", tt.pct, cell, tt.want)
		}
		if strings.ContainsRune(usePctCell(tt.pct), '\x1b') {
			t.Errorf("usePctCell(%v) = %q, want plain text", tt.pct, usePctCell(tt.pct))
		}
	}
}

func TestStorageFilesystemsSorting(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})

	cases := []struct {
		name string
		key  string
		want []string
	}{
		{"use attention order is the default", "",
			[]string{"/boot", "/home", "/", "/run"}},
		{"m sorts by mount asc", "m",
			[]string{"/", "/boot", "/home", "/run"}},
		{"m again flips to desc", "m",
			[]string{"/run", "/home", "/boot", "/"}},
		{"s sorts by size asc", "s",
			[]string{"/boot", "/run", "/", "/home"}},
		{"s again flips to biggest first", "s",
			[]string{"/home", "/", "/run", "/boot"}},
		{"u returns to the use ladder", "u",
			[]string{"/boot", "/home", "/", "/run"}},
	}

	for idx, tc := range cases {
		if tc.key != "" {
			updated, _, handled := s.UpdateKey(keyMsg(tc.key))
			if !handled {
				t.Fatalf("sort key %q not handled", tc.key)
			}
			s = updated.(*storage)
		} else if idx > 0 {
			t.Fatal("table driven misuse: default case must be first")
		}
		if got := fsMounts(s.fsView); !slices.Equal(got, tc.want) {
			t.Errorf("%s: order = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStorageFilesystemsFilter(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})

	if _, _, handled := s.UpdateKey(keyMsg("/")); !handled || !s.filtering {
		t.Fatal("filter mode did not open")
	}
	// "btrfs" matches a fstype, proving the query spans device, mount
	// and type.
	for _, r := range "btrfs" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/home"}) {
		t.Fatalf("filter 'btrfs': %v", got)
	}
	if !strings.Contains(s.View(100, 24), `filter "btrfs"`) {
		t.Error("status line must show the active filter")
	}

	// esc closes the input but keeps the applied filter.
	if _, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc}); !handled || s.filtering {
		t.Fatal("esc must close filter mode")
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/home"}) {
		t.Fatalf("closed filter must keep rows applied: %v", got)
	}

	// A fresh query: "boot" matches the mount point.
	s.UpdateKey(keyMsg("/"))
	s.filter.SetValue("")
	for _, r := range "boot" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/boot"}) {
		t.Fatalf("filter 'boot': %v", got)
	}

	// A no-match query empties the view.
	s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc})
	s.UpdateKey(keyMsg("/"))
	for _, r := range "zzz" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if len(s.fsView) != 0 {
		t.Fatalf("no-match filter must empty the view: %v", fsMounts(s.fsView))
	}
}

func TestStorageDisksSortAndFilter(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.UpdateKey(keyMsg("d"))

	if got := diskNames(s.diskView); !slices.Equal(got, []string{"nvme0n1", "sda", "zram0"}) {
		t.Fatalf("disks default order = %v, want name asc", got)
	}
	// n flips the single disks sort column.
	if _, _, handled := s.UpdateKey(keyMsg("n")); !handled {
		t.Fatal("'n' must be handled in the disks view")
	}
	if got := diskNames(s.diskView); !slices.Equal(got, []string{"zram0", "sda", "nvme0n1"}) {
		t.Fatalf("after n = %v, want name desc", got)
	}

	// The filter spans name and model: "samsung" matches a model only.
	s.UpdateKey(keyMsg("/"))
	for _, r := range "samsung" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if got := diskNames(s.diskView); !slices.Equal(got, []string{"nvme0n1"}) {
		t.Fatalf("filter 'samsung': %v", got)
	}
	if !strings.Contains(s.View(100, 24), `filter "samsung"`) {
		t.Error("status line must show the active filter in the disks view")
	}
}

func TestStorageKeyOverridesApply(t *testing.T) {
	s := newStorageScreenWith(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture},
		map[string]string{"toggle_view": "V", "sort_mount": "M"})

	// M is the overridden mount sort: the default m is no longer
	// claimed and the use ladder stays active.
	if _, _, handled := s.UpdateKey(keyMsg("m")); handled {
		t.Fatal("m must not be claimed after rebinding sort_mount to M")
	}
	if s.fsSort != fsSortUse {
		t.Fatalf("an unclaimed m must leave the use sort, got %v", s.fsSort)
	}

	updated, _, handled := s.UpdateKey(keyMsg("M"))
	s = updated.(*storage)
	if !handled {
		t.Fatal("M must be claimed as the overridden mount sort")
	}
	if s.fsSort != fsSortMount {
		t.Fatalf("sort key = %v, want mount after M", s.fsSort)
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/", "/boot", "/home", "/run"}) {
		t.Errorf("order after M = %v, want mount ascending", got)
	}

	// V is the overridden view toggle: the default d falls through and
	// the view stays on filesystems until V arrives.
	if _, _, handled := s.UpdateKey(keyMsg("d")); handled {
		t.Fatal("d must not be claimed after rebinding toggle_view to V")
	}
	if s.view != storageFilesystems {
		t.Fatalf("view = %v, want filesystems before V", s.view)
	}
	updated, _, handled = s.UpdateKey(keyMsg("V"))
	s = updated.(*storage)
	if !handled {
		t.Fatal("V must be claimed as the overridden view toggle")
	}
	if s.view != storageDisks {
		t.Fatalf("view = %v, want disks after V", s.view)
	}
}

func TestStorageTickRearmsOwnCadence(t *testing.T) {
	lister := &fakeStorageLister{filesystems: fsFixture, disks: diskFixture}
	s := newStorageScreen(t, lister)
	if lister.fsCalls != 1 || lister.diskCalls != 1 {
		t.Fatalf("fixture must have collected once, got fs=%d disk=%d", lister.fsCalls, lister.diskCalls)
	}

	// The shell's 2 s RefreshMsg drives the dashboard and processes
	// screens; Storage must ignore it and keep its own 30 s cadence
	// (ARCHITECTURE.md §3).
	updated, cmd := s.Update(RefreshMsg{})
	s = updated.(*storage)
	if cmd != nil {
		t.Error("RefreshMsg must not trigger a storage collection")
	}
	if lister.fsCalls != 1 || lister.diskCalls != 1 {
		t.Errorf("RefreshMsg must not re-collect: fs=%d disk=%d", lister.fsCalls, lister.diskCalls)
	}

	// The screen's own tick re-collects both halves and re-arms.
	updated, cmd = s.Update(storageTickMsg{})
	s = updated.(*storage)
	if cmd == nil {
		t.Fatal("the tick must re-arm the cadence")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("the tick must re-arm collect and the next tick, got %T len %d", batch, len(batch))
	}
	s.Update(batch[0]())
	if lister.fsCalls != 2 || lister.diskCalls != 2 {
		t.Errorf("the re-armed collect must fetch fresh listings: fs=%d disk=%d",
			lister.fsCalls, lister.diskCalls)
	}
}

// TestStorageErrorAndCollectingStates pins the three status-line
// states per view: the error of the ACTIVE view's half — one failed
// half never blanks the other — the collecting state until the first
// round lands, and the listing summary.
func TestStorageErrorAndCollectingStates(t *testing.T) {
	// Before the first round: collecting.
	fresh := newStorage(&fakeStorageLister{}, theme.Dark(), defaultStorageInterval, nil)
	if out := fresh.View(100, 24); !strings.Contains(out, "collecting...") {
		t.Errorf("fresh filesystems view must show collecting..., got:\n%s", out)
	}

	// A round with a failed filesystems half and a healthy disks half.
	lister := &fakeStorageLister{
		disks: diskFixture,
		fsErr: errors.New("no proc mounts"),
	}
	s := newStorage(lister, theme.Dark(), defaultStorageInterval, nil)
	updated, _ := s.Update(s.collect()())
	s = updated.(*storage)
	if !s.disksLoaded || s.fsLoaded {
		t.Fatalf("round state: fsLoaded=%v (want false on error) disksLoaded=%v (want true)",
			s.fsLoaded, s.disksLoaded)
	}
	if out := s.View(100, 24); !strings.Contains(out, "n/a (no proc mounts)") {
		t.Errorf("filesystems view must show its collection error:\n%s", out)
	}

	// The disks half of the same round is fine and renders normally.
	s.UpdateKey(keyMsg("d"))
	out := s.View(100, 24)
	if !strings.Contains(out, "3 disks · sort name ↑") {
		t.Errorf("the healthy disks half must render despite the fs error:\n%s", out)
	}
	if strings.Contains(out, "n/a") {
		t.Errorf("the disks view must not inherit the filesystems error:\n%s", out)
	}

	// An empty round renders as a zero-row listing, not an error.
	empty := newStorageScreen(t, &fakeStorageLister{})
	if out := empty.View(100, 24); !strings.Contains(out, "0 filesystems") {
		t.Errorf("empty round must show the zero-row summary:\n%s", out)
	}
}

func TestStorageCursorKeptOnRefresh(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	// Default use ladder: /boot, /home, /, /run. Move to /home.
	if _, _, handled := s.UpdateKey(keyMsg("down")); !handled {
		t.Fatal("down must be handled")
	}
	if got := s.fsView[s.table.Cursor()].Mount; got != "/home" {
		t.Fatalf("cursor on %q, want /home", got)
	}

	// A refreshed round flips the ladder — / jumps to 95% — and the
	// cursor must stay on /home.
	refreshed := slices.Clone(fsFixture)
	refreshed[0].Used = 95 << 30
	refreshed[0].Avail = 5 << 30
	refreshed[0].UsedPct = 95
	updated, _ := s.Update(storageDataMsg{filesystems: refreshed})
	s = updated.(*storage)
	if got := s.fsView[s.table.Cursor()].Mount; got != "/home" {
		t.Fatalf("cursor drifted to %q after refresh, want /home", got)
	}
}

func TestStorageNavKeysClaimedAndOthersFallThrough(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})

	if _, _, handled := s.UpdateKey(keyMsg("down")); !handled {
		t.Fatal("navigation keys must be claimed by the screen")
	}
	if s.table.Cursor() != 1 {
		t.Errorf("cursor = %d, want 1 after down", s.table.Cursor())
	}

	// Keys outside the screen keymap fall through to the global map
	// (q quits, ? helps, tab cycles, j is the shell's up).
	for _, k := range []string{"q", "?", "j", "tab"} {
		if _, _, handled := s.UpdateKey(keyMsg(k)); handled {
			t.Errorf("key %q must fall through to the global keymap", k)
		}
	}
}

// TestStorageStaleRoundAgesPerHalf pins the §5 keeps-last-good state
// per view: a failed filesystems round keeps the last good rows while
// the active view's status line carries the error plus the muted age
// of those rows, and the healthy disks half of the same screen stays
// untouched by the error and the age.
func TestStorageStaleRoundAgesPerHalf(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})

	// The next round fails the filesystems half only.
	s.lister = &fakeStorageLister{fsErr: errors.New("no proc mounts"), disks: diskFixture}
	updated, _ := s.Update(s.collect()())
	s = updated.(*storage)
	s.fsLastGood = time.Now().Add(-45 * time.Second)

	out := s.View(100, 24) // filesystems view is active
	for _, want := range []string{"n/a (no proc mounts)", "stale 45s", "/home"} {
		if !strings.Contains(out, want) {
			t.Errorf("stale fs half must keep the error, the age and the rows, missing %q:\n%s", want, out)
		}
	}

	// The disks half of the same screen is healthy: no error, no age.
	s.UpdateKey(keyMsg("d"))
	out = s.View(100, 24)
	if strings.Contains(out, "stale") || strings.Contains(out, "no proc mounts") {
		t.Errorf("the healthy disks view must carry neither the fs error nor its age:\n%s", out)
	}
}

func TestStorageClickSelectsRow(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.View(100, 24)
	if len(s.table.Rows()) < 2 {
		t.Fatalf("fixture needs at least two rows, got %d", len(s.table.Rows()))
	}
	if s.table.Cursor() != 0 {
		t.Fatalf("precondition: cursor = %d, want 0", s.table.Cursor())
	}

	updated, cmd, handled := s.UpdateMouse(mousePress(tea.MouseButtonLeft, 2, 2))
	s = updated.(*storage)
	if !handled {
		t.Fatal("a left press on a table row must be claimed")
	}
	if cmd != nil {
		t.Error("selecting a row must not emit a command")
	}
	if s.table.Cursor() != 1 {
		t.Errorf("cursor = %d, want the clicked row 1", s.table.Cursor())
	}

	// The disks view shares the mapping; `d` resets the cursor to the top.
	updated, _, _ = s.UpdateKey(keyMsg("d"))
	s = updated.(*storage)
	s.View(100, 24)
	if s.table.Cursor() != 0 {
		t.Fatalf("after d: cursor = %d, want 0", s.table.Cursor())
	}
	updated, cmd, handled = s.UpdateMouse(mousePress(tea.MouseButtonLeft, 2, 2))
	s = updated.(*storage)
	if !handled {
		t.Fatal("a left press on a disks row must be claimed")
	}
	if cmd != nil {
		t.Error("selecting a disks row must not emit a command")
	}
	if s.table.Cursor() != 1 {
		t.Errorf("disks cursor = %d, want the clicked row 1", s.table.Cursor())
	}

	cursor := s.table.Cursor()
	updated, cmd, handled = s.UpdateMouse(mousePress(tea.MouseButtonLeft, 2, 0))
	s = updated.(*storage)
	if handled || cmd != nil {
		t.Errorf("header press: handled=%v cmd=%v, want unclaimed without a command", handled, cmd)
	}
	if s.table.Cursor() != cursor {
		t.Errorf("header press moved the cursor to %d, want %d", s.table.Cursor(), cursor)
	}
}

// TestStorageWheelMovesSelection pins the mouse-navigation parity with the
// arrow keys: one wheel notch moves exactly one row, clamped at both ends.
// Wheel events over the sidebar carry negative local coordinates, and a
// notch below the table (filter/status lines) falls through to the shell.
func TestStorageWheelMovesSelection(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.View(100, 24)

	cases := []struct {
		name   string
		button tea.MouseButton
		want   int
	}{
		{"wheel down steps one row", tea.MouseButtonWheelDown, 1},
		{"second notch steps one more", tea.MouseButtonWheelDown, 2},
		{"wheel up steps back one", tea.MouseButtonWheelUp, 1},
	}
	for _, tc := range cases {
		updated, cmd, handled := s.UpdateMouse(mousePress(tc.button, 2, 2))
		s = updated.(*storage)
		if !handled || cmd != nil {
			t.Fatalf("%s: handled=%v cmd=%v, want claimed without a command", tc.name, handled, cmd)
		}
		if s.table.Cursor() != tc.want {
			t.Errorf("%s: cursor = %d, want %d", tc.name, s.table.Cursor(), tc.want)
		}
	}

	// Both ends clamp instead of wrapping.
	s.table.SetCursor(len(s.fsView) - 1)
	updated, _, _ := s.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 2, 2))
	s = updated.(*storage)
	if got, want := s.table.Cursor(), len(s.fsView)-1; got != want {
		t.Errorf("wheel down at the end: cursor = %d, want %d", got, want)
	}
	s.table.SetCursor(0)
	updated, _, _ = s.UpdateMouse(mousePress(tea.MouseButtonWheelUp, 2, 2))
	s = updated.(*storage)
	if s.table.Cursor() != 0 {
		t.Errorf("wheel up at the start: cursor = %d, want 0", s.table.Cursor())
	}

	// Over the sidebar the shell owns the event.
	if _, _, handled := s.UpdateMouse(mousePress(tea.MouseButtonWheelDown, -1, 2)); handled {
		t.Error("wheel over the sidebar must fall through to the shell")
	}
	// Below the table the filter and status lines keep their own rows.
	for _, y := range []int{s.table.Height() + 1, 23} {
		if _, _, handled := s.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 2, y)); handled {
			t.Errorf("wheel over row %d (outside the table) must fall through", y)
		}
	}

	// The disks view gets the same wheel.
	updated, _, _ = s.UpdateKey(keyMsg("d"))
	s = updated.(*storage)
	s.View(100, 24)
	updated, _, handled := s.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 2, 2))
	s = updated.(*storage)
	if !handled || s.table.Cursor() != 1 {
		t.Errorf("disks wheel: handled=%v cursor=%d, want handled on row 1", handled, s.table.Cursor())
	}
}

// TestStorageEscClearsAppliedFilter pins the two-step esc: the first esc
// closes the filter input and keeps the query applied (rows stay narrowed),
// the second clears the query and restores the full listing. With no filter,
// esc falls through to the shell.
func TestStorageEscClearsAppliedFilter(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	if _, _, handled := s.UpdateKey(keyMsg("/")); !handled || !s.filtering {
		t.Fatal("filter mode did not open")
	}
	for _, r := range "boot" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/boot"}) {
		t.Fatalf("filter 'boot': %v", got)
	}

	// First esc closes the input, keeping the filter applied.
	if _, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc}); !handled || s.filtering {
		t.Fatal("esc must close filter mode")
	}
	if got := fsMounts(s.fsView); !slices.Equal(got, []string{"/boot"}) {
		t.Fatalf("closed filter must keep rows applied: %v", got)
	}

	// Second esc clears the query and restores every row.
	updated, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc})
	s = updated.(*storage)
	if !handled {
		t.Fatal("esc must clear an applied filter")
	}
	if s.filter.Value() != "" {
		t.Errorf("filter value = %q, want empty", s.filter.Value())
	}
	if got := len(s.fsView); got != len(fsFixture) {
		t.Errorf("cleared filter left %d rows, want %d", got, len(fsFixture))
	}

	// No filter: esc belongs to the shell (stack pop / back).
	if _, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc}); handled {
		t.Error("esc with no filter must fall through to the shell")
	}
}

// TestStorageEmptyState pins the per-view empty message: a filter that
// keeps no row says so instead of leaving a blank table with only the
// header.
func TestStorageEmptyState(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.UpdateKey(keyMsg("/"))
	for _, r := range "zzz" {
		s.UpdateKey(keyMsg(string(r)))
	}
	s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc})

	if out := s.View(100, 24); !strings.Contains(out, `no filesystems match "zzz"`) {
		t.Errorf("empty filesystems filter must explain the empty table:\n%s", out)
	}

	updated, _, _ := s.UpdateKey(keyMsg("d"))
	s = updated.(*storage)
	if out := s.View(100, 24); !strings.Contains(out, `no disks match "zzz"`) {
		t.Errorf("empty disks filter must explain the empty table:\n%s", out)
	}

	// A healthy round with no rows collects into the same empty state
	// instead of a bare header.
	empty := newStorageScreen(t, &fakeStorageLister{})
	if out := empty.View(100, 24); !strings.Contains(out, "no filesystems collected") {
		t.Errorf("empty round must explain the empty table:\n%s", out)
	}
}

// TestStorageTableCellsArePlain is the regression guard for the ANSI cell
// corruption: bubbles/table v1.0.0 truncates cell values with
// runewidth.Truncate, which counts escape runes as display width; a styled
// cell is cut mid-sequence and its unterminated CSI swallows the leading
// cells of the following rendered line (rows overlaying the sidebar and
// stale rows surviving a clear). Only plain values may reach the widget.
func TestStorageTableCellsArePlain(t *testing.T) {
	check := func(name string, rows []table.Row) {
		t.Helper()
		for i, row := range rows {
			for j, cell := range row {
				if strings.ContainsRune(cell, '\x1b') {
					t.Errorf("%s row %d cell %d carries an escape: %q", name, i, j, cell)
				}
			}
		}
	}
	check("filesystems", fsRowsFor(fsFixture, 100))
	check("disks", diskRowsFor(diskFixture, 100))
	for _, cols := range [][]table.Column{fsColumnsFor(100), diskColumnsFor(100)} {
		for _, col := range cols {
			if strings.ContainsRune(col.Title, '\x1b') {
				t.Errorf("column title %q must stay plain", col.Title)
			}
		}
	}
}

// TestStorageUsePctColorPaintedWithoutChangingWidth pins the render-time
// colorization: the USE% value gets the threshold color while the pane's
// visible geometry is untouched (a styled cell would otherwise shift or
// corrupt the following line), and in the no-color profile the painter is a
// no-op.
func TestStorageUsePctColorPaintedWithoutChangingWidth(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.View(100, 24)
	rendered := s.table.View()
	cols := fsColumnsFor(100)

	// The plain profile (TestMain sets NO_COLOR) passes the table through.
	if got := paintUsePct(rendered, cols, s.theme); got != rendered {
		t.Errorf("no-color painting changed the table:\n%q", got)
	}

	old := lipgloss.DefaultRenderer().ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)

	painted := paintUsePct(rendered, cols, s.theme)
	if ansi.Strip(painted) != ansi.Strip(rendered) {
		t.Errorf("painting changed the visible text:\nplain:   %q\npainted: %q",
			ansi.Strip(rendered), ansi.Strip(painted))
	}
	for _, line := range strings.Split(painted, "\n") {
		if got, want := lipgloss.Width(line), 100; got != want {
			t.Errorf("painted line width = %d, want %d: %q", got, want, line)
		}
	}
	th := s.theme
	for _, want := range []struct {
		pct  float64
		text string
	}{
		{99, "99%"}, // fixture /boot: danger
		{80, "80%"}, // fixture /home: warning
		{20, "20%"}, // fixture /: success
	} {
		prefix, ok := foregroundSGR(usePctColor(want.pct, th))
		if !ok {
			t.Fatalf("no SGR emitted for %v%%", want.pct)
		}
		if !strings.Contains(painted, prefix+want.text) {
			t.Errorf("painted table missing the %s value in its threshold color", want.text)
		}
	}
}
