package screens

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/input"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// defaultLogsInterval is the Logs refresh cadence of ARCHITECTURE.md
// §3: "follow, ~1 s" — deliberately faster than the shell-wide 2 s
// RefreshMsg, because a journal tail is worth watching live and a
// local sdjournal round is cheap. It is the built-in default the
// config `intervals.logs` override replaces.
const defaultLogsInterval = time.Second

// The follow pipeline's batch sizes: the first load shows the newest
// 200 lines, each 1 s round fetches at most 500 more, and the buffer
// keeps the newest 1000 so a live tail never grows without bound.
const (
	logsTailCount   = 200
	logsFollowCount = 500
	logsBufferCap   = 1000
)

// logTimeLayout is the per-line timestamp format of the log view.
const logTimeLayout = "Jan 02 15:04:05"

// logWheelStep is how many entries one wheel notch moves: one, the exact
// step the arrow keys take, so the wheel and the keyboard never disagree.
const logWheelStep = 1

// logsTickMsg re-arms one round of the follow cadence.
type logsTickMsg struct{}

// entriesMsg carries one journal round: the entries a Tail or After
// returned, the new head cursor, or the error that killed the round.
type entriesMsg struct {
	entries []core.JournalEntry
	cursor  string
	err     error
}

// logsKeys holds the configurable actions of the logs screen.
type logsKeys struct {
	Filter, Follow, Enter, Copy key.Binding
}

// defaultLogsKeys returns the built-in logs bindings.
func defaultLogsKeys() logsKeys {
	return logsKeys{
		Filter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Follow: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "follow")),
		Enter:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open entry")),
		Copy:   key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy entry")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *logsKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"filter": &k.Filter,
		"follow": &k.Follow,
		"enter":  &k.Enter,
		"copy":   &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *logsKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "logs", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "logs", action)
		}
	}
	for action, keyStr := range overrides {
		keyStr = strings.TrimSpace(keyStr)
		binding := slots[action]
		*binding = key.NewBinding(
			key.WithKeys(keyStr),
			key.WithHelp(keyStr, binding.Help().Desc),
		)
	}
	return nil
}

// hints returns the bindings in help-overlay order; the navigation
// bindings between follow and enter are built-in and fixed.
func (k *logsKeys) hints() []key.Binding {
	return []key.Binding{
		k.Filter,
		k.Follow,
		key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "select")),
		key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "page")),
		key.NewBinding(key.WithKeys("home", "end"), key.WithHelp("home/end", "first/last")),
		k.Enter,
		k.Copy,
	}
}

// logs is the journal tail screen: the live log view collected through
// the JournalReader port with follow/pause scrolling and a
// client-side filter over unit and message. Every line is a selectable
// entry, shared by the keyboard (arrows, page, home/end then enter) and
// the mouse (wheel and click), so the two input paths never disagree
// (ARCHITECTURE.md §6's parity rule).
//
// Logs keeps no stale-age bookkeeping, deliberately: the buffer is a
// tail of historical entries that carry their own timestamp in every
// rendered line, so a failed follow round leaves the shown entries
// honestly dated — "stale Ns" would misdescribe historical data. The
// other keeps-last-good screens of §5 show current-state snapshots,
// where the age of the shown data is the missing signal; here the
// error line itself says the tail stopped following.
type logs struct {
	reader core.JournalReader
	theme  theme.Theme

	interval time.Duration // the screen's own follow cadence

	keys logsKeys

	entries []core.JournalEntry // consumed buffer, oldest first
	view    []core.JournalEntry // filtered slice backing the viewport
	lines   []string            // rendered lines parallel to view, priority-colored
	plain   []string            // uncolored lines parallel to view, for the selection bar
	vp      viewport.Model

	// selected is the index into view the keyboard and mouse act on.
	// It is 0 while the view is empty and otherwise always in range;
	// following pins it to the newest entry.
	selected int
	// dirty marks the viewport content stale after the buffer, filter,
	// selection or width changed. View recomposes once per change
	// instead of re-formatting the whole buffer on every follow tick.
	dirty bool
	// lastWidth is the width the current content was composed for; a
	// resize changes both the selection bar and the clip edge.
	lastWidth int

	filter    textinput.Model
	filtering bool

	// follow keeps the newest line in sight; moving up pauses it and f
	// resumes (ARCHITECTURE.md §3's "follow" is the module's whole
	// point, so the state is explicit, not inferred from the scroll
	// offset). Reaching the newest entry with the arrows or wheel does
	// not resume it: f is the single toggle, so the mode never changes
	// behind the user's back.
	follow bool

	cursor string // newest consumed journal cursor, "" until one lands

	// copier writes one selected entry to the clipboard; tests inject a
	// recorder. copy is the transient "copied" note shared by every
	// copying screen.
	copier Copier
	copy   copyNote

	loaded     bool
	collectErr error
}

// NewLogs builds the logs screen tailing the journal through reader
// and rendering with th. All() passes the live collectors.System and
// the resolved logs cadence; tests inject fakes (ARCHITECTURE.md §2:
// the UI consumes ports). A non-positive interval falls back to the
// built-in §3 default. overrides are the screen's entries of the
// config's screen_keys section.
func NewLogs(reader core.JournalReader, th theme.Theme, interval time.Duration,
	overrides map[string]string) Screen {
	return newLogs(reader, th, interval, overrides)
}

// newLogs is the concrete constructor; tests use it for white-box
// state assertions.
func newLogs(reader core.JournalReader, th theme.Theme, interval time.Duration,
	overrides map[string]string) *logs {
	if interval <= 0 {
		interval = defaultLogsInterval
	}
	filter := input.NewFilter(th)
	filter.Prompt = "/"
	filter.CharLimit = 64
	filter.Width = 30

	// The viewport is this screen's §9 rationale in one component: a
	// growing, scrollable log window is what viewports are for. The
	// screen owns navigation and selection; the viewport only renders
	// the composed content, so its own key and wheel maps stay unused.
	vp := viewport.New(80, 10)

	keys := defaultLogsKeys()
	_ = keys.apply(overrides)

	return &logs{
		reader:    reader,
		theme:     th,
		vp:        vp,
		filter:    filter,
		keys:      keys,
		copier:    DefaultCopier,
		lastWidth: -1,
		// A log tail starts at the bottom and stays there until the
		// user scrolls away.
		follow:   true,
		interval: interval,
	}
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (s *logs) setCopier(copier Copier) {
	if copier != nil {
		s.copier = copier
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
// The priority-colored line cache must be rebuilt, not just recolored
// on the next collection: the theme drives those cached SGR sequences.
func (s *logs) SetTheme(th theme.Theme) {
	s.theme = th
	s.renderLines()
	s.dirty = true
}

// Init starts the follow pipeline: the first entry into the screen
// tails the journal head, and re-entry continues strictly after the
// stored cursor — the router keeps screen instances alive across tab
// switches, and a fresh tail would re-append the same newest window
// the buffer already holds. Both paths batch with the cadence tick.
func (s *logs) Init() tea.Cmd {
	collect := s.tail()
	if s.cursor != "" {
		collect = s.followUp()
	}
	return tea.Batch(collect, s.tick())
}

// tick schedules the next self-armed follow tick on the configured
// cadence. The chain dies naturally while the screen is inactive —
// the router delivers logsTickMsg to the ACTIVE screen only, so
// nobody re-arms it — and Init restarts it on re-entry. That is the
// §5 cancellable-on-switch story: leaving stops the polling,
// re-entering resumes live.
func (s *logs) tick() tea.Cmd {
	return tea.Tick(s.interval, func(time.Time) tea.Msg {
		return logsTickMsg{}
	})
}

// tail fetches the newest journal window; the round rides back as an
// entriesMsg.
func (s *logs) tail() tea.Cmd {
	return func() tea.Msg {
		entries, cursor, err := s.reader.Tail("", logsTailCount)
		return entriesMsg{entries: entries, cursor: cursor, err: err}
	}
}

// followUp fetches whatever was published since the last consumed
// cursor. The cursor is captured when the command is created, not
// when it runs, so an asynchronous round can never race a newer
// cursor into the wrong position.
func (s *logs) followUp() tea.Cmd {
	unit, cursor, limit := "", s.cursor, logsFollowCount
	return func() tea.Msg {
		entries, cur, err := s.reader.After(unit, cursor, limit)
		return entriesMsg{entries: entries, cursor: cur, err: err}
	}
}

// Update stores journal rounds and re-arms the follow cadence. The
// shell's global RefreshMsg (the 2 s cadence of the dashboard and
// processes screens) is deliberately ignored: Logs follows on its own
// 1 s cadence (ARCHITECTURE.md §3). An idle round (nothing new since
// the last cursor) returns before re-deriving the filtered view and
// its rendered cache, so a quiet journal costs the tick alone.
func (s *logs) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case logsTickMsg:
		return s, tea.Batch(s.followUp(), s.tick())
	case copyClearMsg:
		s.copy.clear(msg)
	case entriesMsg:
		if msg.err != nil {
			s.collectErr = msg.err
			if errors.Is(msg.err, core.ErrStaleCursor) {
				// The port's re-Tail signal: drop the position so the
				// next round tails the head instead of wedging on a
				// cursor the journal rotated away.
				s.cursor = ""
			}
			return s, nil
		}
		s.collectErr = nil
		s.loaded = true
		s.cursor = msg.cursor
		if len(msg.entries) == 0 {
			// Nothing new: the buffer, the filter and the selection
			// are unchanged, so the cached render stays valid.
			return s, nil
		}
		s.append(msg.entries)
	}
	return s, nil
}

// append consumes one journal round: it keeps the selection on the
// same entry while paused, trims the oldest lines at the cap, and
// re-derives the view once for the whole round.
func (s *logs) append(entries []core.JournalEntry) {
	anchor, anchored := s.anchorEntry()
	s.entries = append(s.entries, entries...)
	if excess := len(s.entries) - logsBufferCap; excess > 0 {
		// A live tail keeps the newest window: trim the oldest.
		s.entries = s.entries[excess:]
	}
	s.rebuild(anchor, anchored)
}

// anchorEntry captures the entry under the cursor before a buffer or
// filter change. Following has no stable anchor: it always wants the
// newest entry.
func (s *logs) anchorEntry() (core.JournalEntry, bool) {
	if s.follow || s.selected < 0 || s.selected >= len(s.view) {
		return core.JournalEntry{}, false
	}
	return s.view[s.selected], true
}

// UpdateKey applies the screen's keymap, which shadows the global one
// per key (ARCHITECTURE.md §6). Filter mode is exclusive: while open
// it consumes every key.
func (s *logs) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	if s.filtering {
		switch msg.String() {
		case "esc", "enter":
			s.filtering = false
			s.filter.Blur()
			return s, nil, true
		}
		anchor, anchored := s.anchorEntry()
		var cmd tea.Cmd
		s.filter, cmd = s.filter.Update(msg)
		s.rebuild(anchor, anchored)
		return s, cmd, true
	}

	switch {
	case key.Matches(msg, s.keys.Filter):
		s.filtering = true
		s.filter.Focus()
		return s, nil, true
	case key.Matches(msg, s.keys.Follow):
		s.toggleFollow()
		return s, nil, true
	case key.Matches(msg, s.keys.Enter):
		return s, s.openSelected(), true
	case key.Matches(msg, s.keys.Copy):
		return s, s.copySelected(), true
	}

	// Only the navigation keys the screen actually consumes are
	// claimed; every other key falls through to the global keymap
	// (q quits, ? helps, tab cycles — ARCHITECTURE.md §6 shadowing is
	// per-key, not wholesale).
	if delta, ok := s.navStep(msg); ok {
		s.moveSelection(delta)
		return s, nil, true
	}
	return s, nil, false
}

// navStep maps a built-in navigation key to a selection delta. The
// keys are fixed per ARCHITECTURE.md §6, exactly like the table
// screens' arrows, pages and home/end.
func (s *logs) navStep(msg tea.KeyMsg) (int, bool) {
	switch msg.String() {
	case "up":
		return -1, true
	case "down":
		return 1, true
	case "pgup":
		return -s.pageSize(), true
	case "pgdown":
		return s.pageSize(), true
	case "ctrl+u":
		return -s.halfPageSize(), true
	case "ctrl+d":
		return s.halfPageSize(), true
	case "home":
		return -len(s.view), true
	case "end":
		return len(s.view), true
	}
	return 0, false
}

// pageSize is one viewport page of entries.
func (s *logs) pageSize() int {
	if s.vp.Height > 0 {
		return s.vp.Height
	}
	return 1
}

// halfPageSize is half a viewport page, floored at one entry.
func (s *logs) halfPageSize() int {
	return max(1, s.pageSize()/2)
}

// moveSelection moves the cursor by delta entries, clamped at both
// ends. Moving toward older lines pauses following; moving back to the
// newest does not resume it, because f is the explicit toggle.
func (s *logs) moveSelection(delta int) {
	if delta < 0 {
		s.follow = false
	}
	if len(s.view) == 0 || delta == 0 {
		return
	}
	before := s.selected
	s.selected = clampInt(s.selected+delta, 0, len(s.view)-1)
	if s.selected != before {
		s.dirty = true
	}
}

// toggleFollow flips the explicit follow mode; enabling it jumps the
// selection and the window to the newest entry.
func (s *logs) toggleFollow() {
	s.follow = !s.follow
	if s.follow && len(s.view) > 0 {
		s.selected = len(s.view) - 1
	}
	s.dirty = true
}

// UpdateMouse handles the wheel and left clicks inside the viewport.
// Events the shell delivers for the sidebar or the header carry negative
// coordinates, and events outside the pane the viewport rendered (its
// width while set, its height after a View) are ignored, so they fall
// through to the shell. One wheel notch moves the selection exactly one
// entry, the same step the arrow keys take; wheel-up pauses following
// and wheel-down never resumes it. A left press selects the clicked
// entry and opens its detail; a press on the status line or past the
// entries is swallowed without a command.
func (s *logs) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	if msg.X < 0 || msg.Y < 0 {
		return s, nil, false
	}
	if s.vp.Width > 0 && msg.X >= s.vp.Width {
		return s, nil, false
	}
	if s.vp.Height > 0 && msg.Y >= s.vp.Height {
		return s, nil, false
	}
	if msg.Action != tea.MouseActionPress {
		return s, nil, false
	}

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		s.moveSelection(-logWheelStep)
		return s, nil, true
	case tea.MouseButtonWheelDown:
		s.moveSelection(logWheelStep)
		return s, nil, true
	case tea.MouseButtonLeft:
		index := s.vp.YOffset + msg.Y
		if index < 0 || index >= len(s.view) {
			return s, nil, true
		}
		s.selected = index
		s.follow = false
		s.dirty = true
		return s, s.entryDetail(s.view[index]), true
	}
	return s, nil, false
}

// openSelected opens the detail of the cursor entry: the keyboard
// counterpart of clicking a line.
func (s *logs) openSelected() tea.Cmd {
	if s.selected < 0 || s.selected >= len(s.view) {
		return nil
	}
	return s.entryDetail(s.view[s.selected])
}

// copySelected writes the selected entry's plain rendered line to the
// injected clipboard and arms the transient note. An empty view is a no-op:
// there is nothing to copy and no feedback to show.
func (s *logs) copySelected() tea.Cmd {
	if s.selected < 0 || s.selected >= len(s.plain) {
		return nil
	}
	if s.copier != nil {
		s.copier(s.plain[s.selected])
	}
	return s.copy.arm()
}

// entryDetail emits the static detail for one entry. The message keeps its
// physical lines, aligned under the value column, so a stacked traceback or
// a multi-line unit message stays readable; the list row keeps its own
// single-line flattening.
func (s *logs) entryDetail(entry core.JournalEntry) tea.Cmd {
	title := "Log entry"
	if entry.Unit != "" {
		title += " · " + entry.Unit
	}
	message := messageLines(entry.Message)
	fields := [][2]string{
		{"Time", entry.Time.Format("2006-01-02 15:04:05")},
		{"Unit", entry.Unit},
		{"Priority", fmt.Sprintf("%d %s", entry.Priority, logPriorityName(entry.Priority))},
		{"Message", message[0]},
	}
	lines := renderDetailFields(fields)
	indent := strings.Repeat(" ", detailLabelWidth(fields)+2)
	for _, line := range message[1:] {
		lines = append(lines, indent+line)
	}
	return func() tea.Msg {
		return OpenDetailMsg{Title: title, Lines: lines}
	}
}

// logPriorityName maps a syslog priority to its RFC 5424 name.
func logPriorityName(p int) string {
	switch p {
	case 0:
		return "emerg"
	case 1:
		return "alert"
	case 2:
		return "crit"
	case 3:
		return "err"
	case 4:
		return "warning"
	case 5:
		return "notice"
	case 6:
		return "info"
	case 7:
		return "debug"
	}
	return "unknown"
}

// singleLine flattens a message to the one display line the list
// renders, so embedded newlines, carriage returns and tabs can never
// shift the rows the selection and the click hit-test index.
func singleLine(message string) string {
	if !strings.ContainsAny(message, "\r\n\t") {
		return message
	}
	return strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(message)
}

// messageLines splits a journal message into its physical lines, stripping
// the carriage return of a CRLF pair. The entry detail renders one line per
// element so stacked tracebacks and multi-line unit messages stay readable;
// an empty message yields one empty line, so the Message field still renders.
func messageLines(message string) []string {
	lines := strings.Split(message, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// rebuild re-derives the filtered view and its rendered cache from the
// buffer and the filter. A paused selection keeps its entry when that
// entry is still visible; following always lands on the newest entry;
// any other change clamps the cursor to the new bounds.
func (s *logs) rebuild(anchor core.JournalEntry, anchored bool) {
	s.view = s.filterEntries()
	switch {
	case s.follow:
		s.selected = len(s.view) - 1
	case anchored:
		if index := slices.Index(s.view, anchor); index >= 0 {
			s.selected = index
		}
	}
	if len(s.view) == 0 {
		s.selected = 0
	} else {
		s.selected = clampInt(s.selected, 0, len(s.view)-1)
	}
	s.renderLines()
	s.dirty = true
}

// renderLines caches both the priority-colored render and the plain
// text of every view entry, so cursor movement only recomposes the
// viewport string instead of re-formatting the whole buffer.
func (s *logs) renderLines() {
	danger := lipgloss.NewStyle().Foreground(s.theme.Danger)
	warning := lipgloss.NewStyle().Foreground(s.theme.Warning)
	s.plain = make([]string, len(s.view))
	s.lines = make([]string, len(s.view))
	for i, e := range s.view {
		line := e.Time.Format(logTimeLayout) + " · " + e.Unit + " · " + singleLine(e.Message)
		s.plain[i] = line
		switch {
		case e.Priority <= 3:
			s.lines[i] = danger.Render(line)
		case e.Priority == 4:
			s.lines[i] = warning.Render(line)
		default:
			s.lines[i] = line
		}
	}
}

// filterEntries narrows the buffer to entries whose unit or message
// contains the filter query, case-insensitive substring. The journal
// stays unfiltered server-side ("" unit): the client-side filter is
// this slice's job.
func (s *logs) filterEntries() []core.JournalEntry {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	if query == "" {
		return s.entries
	}
	out := make([]core.JournalEntry, 0, len(s.entries))
	for _, e := range s.entries {
		if !strings.Contains(strings.ToLower(e.Unit), query) &&
			!strings.Contains(strings.ToLower(e.Message), query) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// content composes the viewport string: the cached colored lines with
// the selected row painted as a full-width bar, matching the table
// screens' selected-row style.
func (s *logs) content() string {
	if len(s.lines) == 0 {
		return ""
	}
	size := len(s.lines) - 1
	for _, line := range s.lines {
		size += len(line)
	}
	var b strings.Builder
	b.Grow(size)
	for i, line := range s.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		if i == s.selected {
			b.WriteString(s.selectedLine(s.plain[i]))
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

// selectedLine paints one plain entry as the full-width selection bar.
// Truncating and padding before styling keeps the background running to
// the pane edge without letting the style escape the viewport clip.
func (s *logs) selectedLine(line string) string {
	if width := s.vp.Width; width > 0 {
		line = ansi.Truncate(line, width, "…")
		if pad := width - ansi.StringWidth(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
	}
	style := lipgloss.NewStyle().
		Foreground(s.theme.Background).
		Background(s.theme.Primary)
	if s.theme.Mono {
		// Without color the paused entry must stay visible: reverse
		// the full-width line.
		style = style.Reverse(true)
	}
	return style.Render(line)
}

// placeSelection anchors the viewport window on the selection: following
// pins the bottom, a paused cursor scrolls into view only when it leaves
// the pane.
func (s *logs) placeSelection() {
	if len(s.view) == 0 {
		s.vp.GotoTop()
		return
	}
	if s.follow {
		s.vp.GotoBottom()
		return
	}
	height := s.vp.Height
	if height <= 0 {
		return
	}
	if s.selected < s.vp.YOffset {
		s.vp.YOffset = s.selected
	}
	if s.selected >= s.vp.YOffset+height {
		s.vp.YOffset = s.selected - height + 1
	}
	if maxOffset := len(s.view) - height; s.vp.YOffset > maxOffset {
		s.vp.YOffset = maxOffset
	}
	if s.vp.YOffset < 0 {
		s.vp.YOffset = 0
	}
}

// Title implements Screen.
func (s *logs) Title() string { return "Logs" }

// Hints implements Screen: the logs keymap as the help overlay shows
// it below the global section.
func (s *logs) Hints() []key.Binding {
	return s.keys.hints()
}

// View renders the log viewport with a filter line and a status line.
// Content is recomposed only when the buffer, filter, selection or
// width changed; the follow loop's idle rounds cost nothing here.
func (s *logs) View(width, height int) string {
	body := height - 1 // status line
	if s.filtering {
		body--
	}
	if width > 0 {
		s.vp.Width = width
	}
	if body > 0 {
		s.vp.Height = body
	}
	if s.dirty || s.vp.Width != s.lastWidth {
		s.lastWidth = s.vp.Width
		s.vp.SetContent(s.content())
		s.dirty = false
	}
	s.placeSelection()

	muted := lipgloss.NewStyle().Foreground(s.theme.Muted)
	danger := lipgloss.NewStyle().Foreground(s.theme.Danger)

	lines := []string{s.vp.View()}
	if s.filtering {
		lines = append(lines, s.filter.View())
	}
	lines = append(lines, s.statusLine(muted, danger))

	// The viewport renders its own rows; the status line is plain, so
	// the composed height matches body+2 by construction.
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// statusLine composes the one-line footer: collection errors first —
// the error alone, no stale-age fragment: the buffer is a tail of
// historical entries that carry their own timestamps, so aging them
// would misdescribe them (the struct comment documents the call) —
// else the line summary with the follow state and the paused cursor's
// position, the active filter, and — for a genuinely empty buffer —
// journald's unprivileged visibility explained (a filter that matches
// nothing is the user's own doing and names the query instead).
func (s *logs) statusLine(muted, danger lipgloss.Style) string {
	if s.collectErr != nil {
		return danger.Render(fmt.Sprintf("n/a (%v)", s.collectErr))
	}
	if !s.loaded {
		return loadingStatus(muted)
	}
	followState := "paused"
	if s.follow {
		followState = "following"
	}
	parts := []string{fmt.Sprintf("%d lines · %s", len(s.view), followState)}
	if !s.follow && len(s.view) > 0 {
		parts = append(parts, fmt.Sprintf("line %d/%d", s.selected+1, len(s.view)))
	}
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		parts = append(parts, fmt.Sprintf("filter %q", q))
		if len(s.view) == 0 {
			parts = append(parts, fmt.Sprintf("no entries match %q", q))
		}
	}
	if s.copy.status != "" {
		parts = append(parts, s.copy.status)
	}
	if len(s.entries) == 0 {
		parts = append(parts, "no entries — system-wide journal needs systemd-journal group membership")
	}
	return muted.Render(strings.Join(parts, " · "))
}

// clampInt bounds v to [low, high]; high below low means the empty
// range, whose only sensible value is low.
func clampInt(v, low, high int) int {
	if high < low {
		return low
	}
	return min(high, max(low, v))
}
