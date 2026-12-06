package screens

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// afterRound is one scripted strictly-cursor After result.
type afterRound struct {
	entries []core.JournalEntry
	cursor  string
	err     error
}

// fakeJournal scripts JournalReader rounds and records how the screen
// drives it — every cursor and limit passed to After, and the Tail and
// After call counts.
type fakeJournal struct {
	tail       []core.JournalEntry
	tailCursor string
	tailErr    error

	// afterQ scripts the strictly-cursor rounds, front first; an empty
	// queue means "nothing new": After echoes the caller's cursor.
	afterQ []afterRound

	tailCalls    int
	afterCalls   int
	tailLimits   []int
	afterLimits  []int
	afterCursors []string
}

func (f *fakeJournal) Tail(unit string, limit int) ([]core.JournalEntry, string, error) {
	f.tailCalls++
	f.tailLimits = append(f.tailLimits, limit)
	return f.tail, f.tailCursor, f.tailErr
}

func (f *fakeJournal) After(unit string, cursor string, limit int) ([]core.JournalEntry, string, error) {
	f.afterCalls++
	f.afterLimits = append(f.afterLimits, limit)
	f.afterCursors = append(f.afterCursors, cursor)
	if cursor == "" {
		// The port contract: "" behaves like a bounded tail. Serve the
		// tail script without counting it as a Tail call.
		return f.tail, f.tailCursor, f.tailErr
	}
	if len(f.afterQ) == 0 {
		return nil, cursor, nil // nothing new: the head is where we are
	}
	r := f.afterQ[0]
	f.afterQ = f.afterQ[1:]
	return r.entries, r.cursor, r.err
}

// Compile-time proof that the fake satisfies the m4c port, exactly
// like collectors.System does.
var _ core.JournalReader = (*fakeJournal)(nil)

// logFixture is a small journal tail with varied units, priorities and
// messages.
var logFixture = []core.JournalEntry{
	{Time: time.Date(2026, 10, 8, 9, 0, 1, 0, time.UTC), Unit: "sshd.service", Priority: 4, Message: "Accepted publickey for alice"},
	{Time: time.Date(2026, 10, 8, 9, 0, 2, 0, time.UTC), Unit: "nginx.service", Priority: 3, Message: "worker process exited"},
	{Time: time.Date(2026, 10, 8, 9, 0, 3, 0, time.UTC), Unit: "kernel", Priority: 6, Message: "usb 1-2: new device"},
}

// genEntries builds n monotonic entries with messages prefix+index,
// one millisecond apart — bulk entries for the buffer tests.
func genEntries(n int, prefix string, startIndex int) []core.JournalEntry {
	base := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	out := make([]core.JournalEntry, n)
	for i := range out {
		out[i] = core.JournalEntry{
			Time:     base.Add(time.Duration(startIndex+i) * time.Millisecond),
			Unit:     "gen.service",
			Priority: 6,
			Message:  fmt.Sprintf("%s%d", prefix, startIndex+i),
		}
	}
	return out
}

// newLogsScreen builds the logs screen over the given fake and drives
// the first tail round synchronously. Init batches [tail, tick] and
// that batch is lazy — executing it only yields the legs — so the
// fixture runs the tail leg; the 1 s timer leg stays runtime
// territory, executing it here would stall the test (m4b's
// tea.Batch-laziness discovery, at the Logs cadence).
func newLogsScreen(t *testing.T, reader core.JournalReader) *logs {
	t.Helper()
	return newLogsScreenWith(t, reader, nil)
}

// newLogsScreenWith is newLogsScreen with explicit screen_keys
// overrides.
func newLogsScreenWith(t *testing.T, reader core.JournalReader, overrides map[string]string) *logs {
	t.Helper()
	s := newLogs(reader, theme.Dark(), defaultLogsInterval, overrides)
	cmd := s.Init()
	if cmd == nil {
		t.Fatal("Init must tail and start the cadence")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("Init must batch the tail and the cadence tick, got %T len %d", batch, len(batch))
	}
	updated, _ := s.Update(batch[0]())
	s, ok = updated.(*logs)
	if !ok {
		t.Fatalf("Update returned %T", updated)
	}
	if s.collectErr != nil {
		t.Fatalf("fixture tail: err=%v", s.collectErr)
	}
	return s
}

// driveTick runs one follow round synchronously: the tick re-arms
// [followUp, tick], and only the followUp leg is executed — the timer
// leg would block the full interval.
func driveTick(s *logs) tea.Cmd {
	_, cmd := s.Update(logsTickMsg{})
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		panic(fmt.Sprintf("tick must re-arm followUp and the next tick, got %T len %d", batch, len(batch)))
	}
	_, cmd = s.Update(batch[0]())
	return cmd
}

func TestLogsScreenRendersTail(t *testing.T) {
	fake := &fakeJournal{tail: logFixture, tailCursor: "c3"}
	s := newLogsScreen(t, fake)

	if s.cursor != "c3" {
		t.Errorf("cursor = %q, want the tail's head cursor c3", s.cursor)
	}
	if !slices.Equal(fake.tailLimits, []int{logsTailCount}) {
		t.Errorf("tail limit = %v, want %d", fake.tailLimits, logsTailCount)
	}

	view := s.View(100, 24)
	for _, want := range []string{
		"sshd.service", "Accepted publickey for alice",
		"nginx.service", "worker process exited",
		"kernel", "usb 1-2: new device",
		"Oct 08", // the per-line `Jan 02 15:04:05` layout, rendered
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "collecting...") {
		t.Error("a loaded screen must not still say collecting...")
	}
	if !strings.Contains(view, "3 lines · following") {
		t.Errorf("status must summarize the tail:\n%s", view)
	}
}

func TestLogsTickAppendsAndTrims(t *testing.T) {
	fake := &fakeJournal{
		tail:       genEntries(600, "m", 0),
		tailCursor: "c600",
		afterQ: []afterRound{
			{entries: genEntries(500, "m", 600), cursor: "c1100"},
		},
	}
	s := newLogsScreen(t, fake)
	if len(s.entries) != 600 {
		t.Fatalf("fixture tail must hold 600 entries, got %d", len(s.entries))
	}

	driveTick(s)

	if len(s.entries) != logsBufferCap {
		t.Fatalf("buffer must trim to the %d cap, got %d", logsBufferCap, len(s.entries))
	}
	// The oldest 100 entries fell off: m0..m99 gone, m100 survives.
	if got := s.entries[0].Message; got != "m100" {
		t.Errorf("oldest survivor = %q, want m100", got)
	}
	if got := s.entries[len(s.entries)-1].Message; got != "m1099" {
		t.Errorf("newest = %q, want m1099", got)
	}
	if s.cursor != "c1100" {
		t.Errorf("cursor = %q, want c1100", s.cursor)
	}
	if !slices.Equal(fake.afterCursors, []string{"c600"}) {
		t.Errorf("After cursors = %v, want [c600]", fake.afterCursors)
	}
	if !slices.Equal(fake.afterLimits, []int{logsFollowCount}) {
		t.Errorf("After limits = %v, want %d", fake.afterLimits, logsFollowCount)
	}
	if len(s.view) != logsBufferCap {
		t.Errorf("view must show the trimmed buffer, got %d lines", len(s.view))
	}
	if s.selected != len(s.view)-1 {
		t.Errorf("following must keep the newest entry selected: selected=%d view=%d",
			s.selected, len(s.view))
	}
}

func TestLogsFollowPauseAndResume(t *testing.T) {
	fake := &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"}
	s := newLogsScreen(t, fake)

	// A fresh tail starts at the bottom, follows, and selects the
	// newest entry so enter has a target.
	s.View(80, 20)
	if !s.follow || !s.vp.AtBottom() {
		t.Fatalf("fresh tail must follow at the bottom: follow=%v atBottom=%v", s.follow, s.vp.AtBottom())
	}
	if s.selected != len(s.view)-1 {
		t.Fatalf("following must select the newest entry: selected=%d view=%d",
			s.selected, len(s.view))
	}

	// Moving up pauses following and moves the selection one entry.
	updated, _, handled := s.UpdateKey(keyMsg("up"))
	s = updated.(*logs)
	if !handled {
		t.Fatal("up must be claimed by the screen")
	}
	if s.follow {
		t.Error("moving up must pause following")
	}
	if want := len(s.view) - 2; s.selected != want {
		t.Errorf("selected = %d, want %d", s.selected, want)
	}
	if out := s.View(80, 20); !strings.Contains(out, "paused") {
		t.Errorf("status must say paused:\n%s", out)
	}

	// New entries arrive while paused: the selected entry stays the
	// same and following stays off.
	selected := s.view[s.selected].Message
	fake.afterQ = []afterRound{{entries: genEntries(3, "l", 50), cursor: "c53"}}
	driveTick(s)
	s.View(80, 20)
	if s.follow {
		t.Error("a paused tail must stay paused on new entries")
	}
	if got := s.view[s.selected].Message; got != selected {
		t.Errorf("selection moved with the new entries: %q, want %q", got, selected)
	}
	if s.vp.AtBottom() {
		t.Error("a paused tail must not jump to the new entries")
	}

	// f resumes: the selection and the viewport snap back to the
	// newest line.
	updated, _, handled = s.UpdateKey(keyMsg("f"))
	s = updated.(*logs)
	if !handled || !s.follow {
		t.Fatal("f must resume following")
	}
	if s.selected != len(s.view)-1 {
		t.Errorf("resuming must select the newest entry: selected=%d view=%d",
			s.selected, len(s.view))
	}
	out := s.View(80, 20)
	if !s.vp.AtBottom() {
		t.Error("resuming must scroll back to the bottom")
	}
	if !strings.Contains(out, "following") {
		t.Errorf("status must say following:\n%s", out)
	}
}

func TestLogsKeyOverridesApply(t *testing.T) {
	s := newLogsScreenWith(t, &fakeJournal{tail: logFixture, tailCursor: "c3"},
		map[string]string{"follow": "F"})

	if !s.follow {
		t.Fatal("a fresh tail must follow")
	}

	// The default follow key is no longer claimed: f is not a viewport
	// nav key, so it falls through to the global keymap.
	if _, _, handled := s.UpdateKey(keyMsg("f")); handled {
		t.Fatal("f must not be claimed after rebinding follow to F")
	}
	if !s.follow {
		t.Fatal("an unclaimed f must leave following on")
	}

	updated, _, handled := s.UpdateKey(keyMsg("F"))
	s = updated.(*logs)
	if !handled {
		t.Fatal("F must be claimed as the overridden follow key")
	}
	if s.follow {
		t.Fatal("F must toggle following off")
	}
}

func TestLogsFilter(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: logFixture, tailCursor: "c3"})

	// "sshd" matches a unit, "key" would match a message: the query
	// spans unit and message.
	if _, _, handled := s.UpdateKey(keyMsg("/")); !handled || !s.filtering {
		t.Fatal("filter mode did not open")
	}
	for _, r := range "sshd" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if len(s.view) != 1 || s.view[0].Unit != "sshd.service" {
		t.Fatalf("filter 'sshd': %d view entries", len(s.view))
	}
	if out := s.View(100, 24); !strings.Contains(out, `filter "sshd"`) {
		t.Errorf("status line must show the active filter:\n%s", out)
	}

	// Filter mode is exclusive: q belongs to the input, not the shell.
	updated, _, handled := s.UpdateKey(keyMsg("q"))
	s = updated.(*logs)
	if !handled {
		t.Fatal("filter mode must swallow every key")
	}
	// Undo the probe's keystroke so the query stays "sshd".
	s.UpdateKey(tea.KeyMsg{Type: tea.KeyBackspace})

	// esc closes the input but keeps the applied filter.
	if _, _, handled := s.UpdateKey(tea.KeyMsg{Type: tea.KeyEsc}); !handled || s.filtering {
		t.Fatal("esc must close filter mode")
	}
	if len(s.view) != 1 {
		t.Fatalf("closed filter must stay applied: %d view entries", len(s.view))
	}

	// enter closes too; a no-match query empties the view without the
	// empty-journal hint — the buffer is not empty, the filter is.
	s.UpdateKey(keyMsg("/"))
	s.filter.SetValue("")
	for _, r := range "zzz" {
		s.UpdateKey(keyMsg(string(r)))
	}
	if len(s.view) != 0 {
		t.Fatalf("no-match filter must empty the view, got %d", len(s.view))
	}
	out := s.View(100, 24)
	if !strings.Contains(out, "0 lines") {
		t.Errorf("status must count zero view lines:\n%s", out)
	}
	if !strings.Contains(out, `no entries match "zzz"`) {
		t.Errorf("status must name the filter that matched nothing:\n%s", out)
	}
	if strings.Contains(out, "systemd-journal group membership") {
		t.Error("a no-match filter is not an empty journal: no membership hint")
	}
	s.UpdateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if s.filtering {
		t.Fatal("enter must close filter mode")
	}
}

// TestLogsFilterKeepsSelectedMatch pins the filter as a view transform,
// not a selection reset: a selected entry that still matches keeps the
// cursor, and a query that matches nothing empties the view safely.
func TestLogsFilterKeepsSelectedMatch(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: logFixture, tailCursor: "c3"})
	s.View(100, 24)

	// Pause and select the first fixture entry (sshd).
	for range 2 {
		updated, _, _ := s.UpdateKey(keyMsg("up"))
		s = updated.(*logs)
	}
	if s.selected != 0 {
		t.Fatalf("fixture selection = %d, want 0", s.selected)
	}

	s.UpdateKey(keyMsg("/"))
	for _, r := range "sshd" {
		updated, _, _ := s.UpdateKey(keyMsg(string(r)))
		s = updated.(*logs)
	}
	if len(s.view) != 1 || s.view[0].Unit != "sshd.service" {
		t.Fatalf("filter 'sshd': %d view entries", len(s.view))
	}
	if s.selected != 0 {
		t.Errorf("the matching selected entry must keep the cursor: selected=%d", s.selected)
	}

	for _, r := range "zzz" {
		updated, _, _ := s.UpdateKey(keyMsg(string(r)))
		s = updated.(*logs)
	}
	if len(s.view) != 0 || s.selected != 0 {
		t.Errorf("a no-match filter must empty the view safely: %d entries, selected=%d",
			len(s.view), s.selected)
	}
}

func TestLogsStatusStates(t *testing.T) {
	// Before the first round lands: collecting.
	fresh := newLogs(&fakeJournal{}, theme.Dark(), defaultLogsInterval, nil)
	if out := fresh.View(100, 24); !strings.Contains(out, "collecting...") {
		t.Errorf("unloaded screen must say collecting...:\n%s", out)
	}

	// A failed round shows the error.
	failing := newLogs(&fakeJournal{tailErr: errors.New("no journal")}, theme.Dark(), defaultLogsInterval, nil)
	updated, _ := failing.Update(failing.tail()())
	failing = updated.(*logs)
	if out := failing.View(100, 24); !strings.Contains(out, "n/a (no journal)") {
		t.Errorf("failed round must show n/a with the error:\n%s", out)
	}

	// An empty journal is not an error: the honest hint explains
	// journald's unprivileged visibility.
	empty := newLogsScreen(t, &fakeJournal{})
	out := empty.View(100, 24)
	if !strings.Contains(out, "0 lines · following") {
		t.Errorf("empty tail must still summarize:\n%s", out)
	}
	if !strings.Contains(out, "systemd-journal group membership") {
		t.Errorf("empty tail must explain the access model:\n%s", out)
	}
}

func TestLogsStaleCursorRetriesTail(t *testing.T) {
	stale := fmt.Errorf("reader: %w", core.ErrStaleCursor)
	fake := &fakeJournal{tail: logFixture, tailCursor: "c3", afterQ: []afterRound{{err: stale}}}
	s := newLogsScreen(t, fake)

	driveTick(s)

	if s.collectErr == nil {
		t.Fatal("a stale round must surface as a collection error")
	}
	if s.cursor != "" {
		t.Fatalf("stale cursor must be dropped for the re-tail, got %q", s.cursor)
	}
	if out := s.View(100, 24); !strings.Contains(out, "n/a (") {
		t.Errorf("the stale round must show in the status line:\n%s", out)
	}

	// The next round tails per the port's "" semantics and recovers.
	// The rotation that made the cursor stale also vacuumed the old
	// entries away, so the fresh tail serves only what survived.
	fake.tail = []core.JournalEntry{{
		Time: time.Date(2026, 10, 8, 9, 0, 4, 0, time.UTC),
		Unit: "cron.service", Priority: 6, Message: "tick",
	}}
	fake.tailCursor = "c4"
	driveTick(s)

	if s.collectErr != nil {
		t.Fatalf("the re-tail must clear the error, got %v", s.collectErr)
	}
	if s.cursor != "c4" {
		t.Errorf("cursor = %q, want c4 after recovery", s.cursor)
	}
	if !slices.Equal(fake.afterCursors, []string{"c3", ""}) {
		t.Errorf("After cursors = %v, want [c3 ]: the stale drop must re-tail", fake.afterCursors)
	}
	if len(s.entries) != len(logFixture)+1 {
		t.Errorf("recovered buffer = %d entries, want %d", len(s.entries), len(logFixture)+1)
	}
}

func TestLogsReentryContinuesFromCursor(t *testing.T) {
	fake := &fakeJournal{tail: logFixture, tailCursor: "c3"}
	s := newLogsScreen(t, fake)

	// The router keeps screen instances alive across tab switches;
	// re-entry must continue after the stored cursor, not re-tail the
	// same newest window into the buffer a second time.
	cmd := s.Init()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("re-entry Init must batch followUp and the tick, got %T len %d", batch, len(batch))
	}
	s.Update(batch[0]())

	if fake.tailCalls != 1 {
		t.Errorf("re-entry must not re-tail: %d Tail calls", fake.tailCalls)
	}
	if !slices.Equal(fake.afterCursors, []string{"c3"}) {
		t.Errorf("re-entry must resume after the stored cursor, got %v", fake.afterCursors)
	}
}

func TestLogsTickIgnoresShellRefresh(t *testing.T) {
	fake := &fakeJournal{tail: logFixture, tailCursor: "c3"}
	s := newLogsScreen(t, fake)

	// The shell's 2 s RefreshMsg drives the dashboard and processes
	// screens; the Logs screen must ignore it and keep its own 1 s
	// cadence (ARCHITECTURE.md §3).
	updated, cmd := s.Update(RefreshMsg{})
	s = updated.(*logs)
	if cmd != nil {
		t.Error("RefreshMsg must not trigger a logs round")
	}
	if fake.tailCalls != 1 || fake.afterCalls != 0 {
		t.Errorf("RefreshMsg must not re-collect: %d tails, %d afters", fake.tailCalls, fake.afterCalls)
	}

	// The screen's own tick re-arms the follow round and the next tick.
	driveTick(s)
	if fake.afterCalls != 1 {
		t.Errorf("the re-armed followUp must run, got %d After calls", fake.afterCalls)
	}
	if s.cursor != "c3" {
		t.Errorf("an idle After must echo the cursor, got %q", s.cursor)
	}
}

func TestLogsNavKeysClaimedAndOthersFallThrough(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: logFixture, tailCursor: "c3"})

	for _, k := range []string{"up", "down", "pgup", "pgdown", "ctrl+u", "ctrl+d", "home", "end"} {
		if _, _, handled := s.UpdateKey(keyMsg(k)); !handled {
			t.Errorf("navigation key %q must be claimed", k)
		}
	}

	// Keys outside the screen keymap fall through to the global map —
	// k and j included, which stay the sidebar's, exactly like the
	// services and processes screens.
	for _, k := range []string{"q", "?", "j", "k", "tab"} {
		if _, _, handled := s.UpdateKey(keyMsg(k)); handled {
			t.Errorf("key %q must fall through to the global keymap", k)
		}
	}
}

// TestLogsWheelMovesSelectionOneRow pins mouse/keyboard parity: one wheel
// notch moves the selection exactly one row, the same step the arrow keys
// take. Wheel-up pauses following; wheel-down does not resume it, because
// f is the explicit follow toggle.
func TestLogsWheelMovesSelectionOneRow(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})

	s.View(80, 10)
	if !s.follow || !s.vp.AtBottom() {
		t.Fatalf("fresh tail must follow at the bottom: follow=%v atBottom=%v", s.follow, s.vp.AtBottom())
	}
	if want := len(s.view) - 1; s.selected != want {
		t.Fatalf("following must select the newest entry: selected=%d, want %d", s.selected, want)
	}

	updated, _, handled := s.UpdateMouse(mousePress(tea.MouseButtonWheelUp, 1, 1))
	s = updated.(*logs)
	if !handled {
		t.Fatal("the wheel inside the viewport must be claimed")
	}
	if s.follow {
		t.Error("wheel up must pause following")
	}
	if want := len(s.view) - 2; s.selected != want {
		t.Errorf("one wheel notch must move one row: selected=%d, want %d", s.selected, want)
	}
	s.View(80, 10)

	updated, _, handled = s.UpdateMouse(mousePress(tea.MouseButtonWheelDown, 1, 1))
	s = updated.(*logs)
	if !handled {
		t.Fatal("the wheel inside the viewport must be claimed")
	}
	if want := len(s.view) - 1; s.selected != want {
		t.Errorf("wheel down must move one row: selected=%d, want %d", s.selected, want)
	}
	if s.follow {
		t.Error("wheel down must not resume following: f is the explicit toggle")
	}
}

// TestLogsArrowKeysMoveSelection is the keyboard-selection contract: the
// arrows move a visible cursor entry by entry, the window scrolls only
// when the cursor reaches an edge, and the status line names the selected
// position while followed is paused.
func TestLogsArrowKeysMoveSelection(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})
	s.View(80, 10)

	for range 3 {
		updated, _, handled := s.UpdateKey(keyMsg("up"))
		s = updated.(*logs)
		if !handled {
			t.Fatal("up must be claimed")
		}
	}
	if want := len(s.view) - 4; s.selected != want {
		t.Fatalf("selected = %d, want %d after three ups", s.selected, want)
	}
	if s.follow {
		t.Fatal("moving up must pause following")
	}
	if out := s.View(80, 10); !strings.Contains(out, fmt.Sprintf("line %d/%d", s.selected+1, len(s.view))) {
		t.Errorf("status must name the selected line:\n%s", out)
	}

	// Walk the cursor to the top edge: the window scrolls once the
	// cursor leaves the visible pane.
	for range s.vp.Height {
		updated, _, _ := s.UpdateKey(keyMsg("up"))
		s = updated.(*logs)
	}
	s.View(80, 10)
	if s.vp.YOffset != s.selected {
		t.Errorf("the pane must scroll with the cursor at the top edge: offset=%d selected=%d",
			s.vp.YOffset, s.selected)
	}

	// Down moves within the pane without scrolling until the bottom
	// edge; home/end jump to the ends.
	top := s.vp.YOffset
	updated, _, handled := s.UpdateKey(keyMsg("down"))
	s = updated.(*logs)
	if !handled {
		t.Fatal("down must be claimed")
	}
	if s.selected != top+1 || s.vp.YOffset != top {
		t.Errorf("down must move one entry inside the pane: selected=%d offset=%d, want %d/%d",
			s.selected, s.vp.YOffset, top+1, top)
	}
	updated, _, _ = s.UpdateKey(keyMsg("home"))
	s = updated.(*logs)
	s.View(80, 10)
	if s.selected != 0 || s.vp.YOffset != 0 {
		t.Errorf("home must jump to the first entry: selected=%d offset=%d", s.selected, s.vp.YOffset)
	}
	updated, _, _ = s.UpdateKey(keyMsg("end"))
	s = updated.(*logs)
	s.View(80, 10)
	if s.selected != len(s.view)-1 || !s.vp.AtBottom() {
		t.Errorf("end must jump to the newest entry: selected=%d atBottom=%v",
			s.selected, s.vp.AtBottom())
	}
	if s.follow {
		t.Error("end must not resume following: f is the explicit toggle")
	}
}

func TestLogsClickOpensEntryDetail(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})

	s.View(80, 10)
	// Row 0 of the pane renders the entry at the viewport's offset.
	index := s.vp.YOffset
	entry := s.view[index]

	_, cmd, handled := s.UpdateMouse(mousePress(tea.MouseButtonLeft, 1, 0))
	if !handled {
		t.Fatal("a left press inside the viewport must be claimed")
	}
	if cmd == nil {
		t.Fatal("a left press on a log line must emit the detail command")
	}
	if s.selected != index {
		t.Errorf("a click must select the clicked row: selected=%d, want %d", s.selected, index)
	}
	msg, ok := cmd().(OpenDetailMsg)
	if !ok {
		t.Fatalf("click command produced %T, want OpenDetailMsg", cmd())
	}
	if !strings.Contains(msg.Title, entry.Unit) {
		t.Errorf("title %q must name the entry's unit %q", msg.Title, entry.Unit)
	}
	lines := strings.Join(msg.Lines, "\n")
	if !strings.Contains(lines, "Message:") {
		t.Errorf("detail lines missing the Message field:\n%s", lines)
	}
	if !strings.Contains(lines, entry.Message) {
		t.Errorf("detail lines missing the clicked message %q:\n%s", entry.Message, lines)
	}
}

func TestLogsClickOutsideViewportIgnored(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})

	// The last rendered pane row is vp.Height-1; vp.Height belongs to
	// the status line and must fall through to the shell.
	s.View(80, 10)
	_, cmd, handled := s.UpdateMouse(mousePress(tea.MouseButtonLeft, 1, s.vp.Height))
	if handled {
		t.Error("a press on the status line must not be claimed")
	}
	if cmd != nil {
		t.Error("a press outside the viewport must not emit a command")
	}
}

func TestLogsEnterOpensSelectedEntry(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})

	s.View(80, 10)
	for range 3 {
		updated, _, _ := s.UpdateKey(keyMsg("up"))
		s = updated.(*logs)
	}
	entry := s.view[s.selected]
	if entry.Message != "l46" {
		t.Fatalf("fixture selection = %q, want l46 after three ups", entry.Message)
	}

	_, cmd, handled := s.UpdateKey(keyMsg("enter"))
	if !handled {
		t.Fatal("enter must be claimed by the logs keymap")
	}
	if cmd == nil {
		t.Fatal("enter must emit the detail command")
	}
	msg, ok := cmd().(OpenDetailMsg)
	if !ok {
		t.Fatalf("enter command produced %T, want OpenDetailMsg", cmd())
	}
	if lines := strings.Join(msg.Lines, "\n"); !strings.Contains(lines, entry.Message) {
		t.Errorf("detail lines missing the selected entry %q:\n%s", entry.Message, lines)
	}
}

// TestLogsSelectionAnchorsOnNewEntries pins the paused-tail identity: new
// entries append at the end while the selected entry keeps its content and
// the pane does not jump to the newcomers.
func TestLogsSelectionAnchorsOnNewEntries(t *testing.T) {
	fake := &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"}
	s := newLogsScreen(t, fake)
	s.View(80, 10)
	for range 5 {
		updated, _, _ := s.UpdateKey(keyMsg("up"))
		s = updated.(*logs)
	}
	selected := s.view[s.selected].Message

	fake.afterQ = []afterRound{{entries: genEntries(3, "n", 50), cursor: "c53"}}
	driveTick(s)
	s.View(80, 10)

	if got := s.view[s.selected].Message; got != selected {
		t.Errorf("selection moved with the appended entries: %q, want %q", got, selected)
	}
}

// TestLogsPageKeysMoveByPage pins the built-in page steps: pgup/pgdown a
// viewport page, ctrl+u/ctrl+d half of it, all moving the selection and
// pausing following on the way toward older lines.
func TestLogsPageKeysMoveByPage(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(100, "l", 0), tailCursor: "c100"})
	s.View(80, 10) // nine rows of entries: page 9, half page 4

	updated, _, _ := s.UpdateKey(keyMsg("pgup"))
	s = updated.(*logs)
	if s.follow {
		t.Fatal("pgup must pause following")
	}
	if want := 99 - s.vp.Height; s.selected != want {
		t.Errorf("pgup selected = %d, want %d", s.selected, want)
	}

	updated, _, _ = s.UpdateKey(keyMsg("ctrl+u"))
	s = updated.(*logs)
	if want := 90 - s.halfPageSize(); s.selected != want {
		t.Errorf("ctrl+u selected = %d, want %d", s.selected, want)
	}

	updated, _, _ = s.UpdateKey(keyMsg("ctrl+d"))
	s = updated.(*logs)
	if s.selected != 90 {
		t.Errorf("ctrl+d selected = %d, want 90", s.selected)
	}

	updated, _, _ = s.UpdateKey(keyMsg("pgdown"))
	s = updated.(*logs)
	if s.selected != len(s.view)-1 {
		t.Errorf("pgdown selected = %d, want the newest entry %d", s.selected, len(s.view)-1)
	}
}

// TestLogsMultilineMessageStaysOneRow pins the row model the selection and
// the click hit-test depend on: an entry is exactly one display row, even
// when its message carries newlines or tabs.
func TestLogsMultilineMessageStaysOneRow(t *testing.T) {
	entries := []core.JournalEntry{
		{Time: time.Date(2026, 10, 8, 9, 0, 1, 0, time.UTC), Unit: "app.service",
			Priority: 6, Message: "first line\nsecond\tline"},
		{Time: time.Date(2026, 10, 8, 9, 0, 2, 0, time.UTC), Unit: "app.service",
			Priority: 6, Message: "next entry"},
	}
	s := newLogsScreen(t, &fakeJournal{tail: entries, tailCursor: "c2"})
	s.View(80, 10)

	if len(s.plain) != 2 {
		t.Fatalf("cached rows = %d, want 2", len(s.plain))
	}
	if strings.ContainsAny(s.plain[0], "\r\n\t") {
		t.Errorf("a multiline message must flatten to one row: %q", s.plain[0])
	}
	if !strings.Contains(s.plain[0], "first line second line") {
		t.Errorf("flattened row = %q, want both message lines", s.plain[0])
	}
}

// TestLogsSelectionAnchorsAcrossTrim pins the buffer cap interaction: when
// new entries push the oldest ones out, a paused selection follows its own
// entry instead of the shifted index.
func TestLogsSelectionAnchorsAcrossTrim(t *testing.T) {
	fake := &fakeJournal{
		tail:       genEntries(600, "m", 0),
		tailCursor: "c600",
		afterQ: []afterRound{
			{entries: genEntries(500, "n", 600), cursor: "c1100"},
		},
	}
	s := newLogsScreen(t, fake)
	s.View(80, 10)

	// Pause on an entry that survives the trim (the oldest 100 fall off).
	s.follow = false
	s.selected = 550
	want := s.view[s.selected].Message
	if want != "m550" {
		t.Fatalf("fixture selection = %q, want m550", want)
	}

	driveTick(s)
	s.View(80, 10)

	if len(s.view) != logsBufferCap {
		t.Fatalf("buffer = %d entries, want %d", len(s.view), logsBufferCap)
	}
	if got := s.view[s.selected].Message; got != want {
		t.Errorf("the selection must follow its entry across the trim: %q, want %q", got, want)
	}
}

// TestLogsIdleTickLeavesContentClean pins the follow loop's no-op path: an
// After round that returns nothing must not re-filter and re-render the
// whole buffer every second.
func TestLogsIdleTickLeavesContentClean(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: genEntries(50, "l", 0), tailCursor: "c50"})
	s.View(80, 10)
	if s.dirty {
		t.Fatal("View must flush the pending content")
	}

	driveTick(s)

	if s.dirty {
		t.Error("an idle follow round must not rebuild the view")
	}
}

func TestLogsEnterEmptyViewIsNoOp(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{})

	_, cmd, handled := s.UpdateKey(keyMsg("enter"))
	if !handled {
		t.Error("enter must be claimed even when the tail is empty")
	}
	if cmd != nil {
		t.Error("enter on an empty view must not emit a command")
	}
}

// mousePress builds the press bubbletea delivers for button at pane
// coordinates x, y.
func mousePress(button tea.MouseButton, x, y int) tea.MouseMsg {
	return tea.MouseMsg(tea.MouseEvent{
		Action: tea.MouseActionPress,
		Button: button,
		X:      x,
		Y:      y,
	})
}

func TestLogsHints(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: logFixture, tailCursor: "c3"})
	want := []string{"filter", "follow", "select", "page", "first/last", "open entry", "copy entry"}
	for _, b := range s.Hints() {
		if !slices.Contains(want, b.Help().Desc) {
			t.Errorf("unexpected hint %q", b.Help().Desc)
		}
	}
	if len(s.Hints()) != len(want) {
		t.Errorf("Hints = %d bindings, want %d", len(s.Hints()), len(want))
	}
}

// TestLogsFailedRoundCarriesNoStaleAge pins the stale-age exemption
// for this screen: the buffer is a tail of historical entries that
// carry their own timestamps in every line, so a failed follow round
// surfaces the error alone — aging historical entries would
// misdescribe them (the struct comment documents the call).
func TestLogsFailedRoundCarriesNoStaleAge(t *testing.T) {
	s := newLogsScreen(t, &fakeJournal{tail: logFixture, tailCursor: "c3"})

	updated, _ := s.Update(entriesMsg{err: errors.New("journal closed")})
	s = updated.(*logs)
	out := s.View(100, 24)
	if !strings.Contains(out, "n/a (journal closed)") {
		t.Errorf("the failed follow round must surface its error:\n%s", out)
	}
	if strings.Contains(out, "stale") {
		t.Errorf("historical entries carry their own timestamps; no stale-age fragment belongs here:\n%s", out)
	}
	// The buffered entries stay visible under the error.
	if !strings.Contains(out, "sshd.service") {
		t.Errorf("the collected buffer must keep rendering under the error:\n%s", out)
	}
}
