package screens

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// The Users module's two cadences of ARCHITECTURE.md §3: sessions at
// 10 s — logins change on human timescales, and a fresh login
// showing up within ten seconds feels live enough — and attempts at
// 30 s — an audit trail accumulates rather than changes, and every
// round re-walks a bounded sshd journal window, which is not a 10 s
// job. Two chains, one screen: each re-arms itself and dies
// independently while the screen is inactive (the network screen's
// two-cadence shape). Both are the built-in defaults the config
// `intervals.users.sessions` and `intervals.users.attempts` overrides
// replace.
const (
	defaultSessionsInterval = 10 * time.Second
	defaultAttemptsInterval = 30 * time.Second
)

// sessionsTickMsg re-arms one round of the 10 s chain.
type sessionsTickMsg struct{}

// attemptsTickMsg re-arms one round of the 30 s chain.
type attemptsTickMsg struct{}

// sessionsDataMsg carries one sessions round: the listing plus its
// own error — one failed chain never blanks the other view (§5, the
// network screen's per-half error persistence).
type sessionsDataMsg struct {
	sessions []core.UserSession
	err      error
}

// attemptsDataMsg carries one attempts round: the bounded listing
// plus its own error.
type attemptsDataMsg struct {
	attempts []core.SSHAttempt
	err      error
}

// accessView is which of the two listings the table renders; `v`
// cycles them. Both views ride their own collection chains, so a
// swap re-renders without re-collecting.
type accessView int

const (
	accessSessions accessView = iota
	accessAttempts
)

func (v accessView) String() string {
	if v == accessAttempts {
		return "attempts"
	}
	return "sessions"
}

// accessTimeLayout renders both views' time columns — the logs
// screen's layout, so timestamps read identically across screens.
const accessTimeLayout = "Jan 02 15:04:05"

// accessKeys holds the configurable actions of the Users screen.
type accessKeys struct {
	CycleView, Copy key.Binding
}

// defaultAccessKeys returns the built-in Users bindings.
func defaultAccessKeys() accessKeys {
	return accessKeys{
		CycleView: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "sessions/attempts view")),
		Copy:      key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy row")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *accessKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"cycle_view": &k.CycleView,
		"copy":       &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *accessKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "users", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "users", action)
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

// hints returns the bindings in help-overlay order.
func (k *accessKeys) hints() []key.Binding {
	return []key.Binding{k.CycleView, k.Copy}
}

// access is the Users screen: the login sessions and recent SSH
// attempts of m6b's collectors, cycled by `v`, one table per view
// with per-view loading/error state (§5). Read-only by design
// (ARCHITECTURE.md §7): no modal, no actions.
type access struct {
	sessions core.SessionLister
	attempts core.SSHAttemptLister
	theme    theme.Theme

	keys accessKeys

	// copier writes the selected row to the clipboard; tests inject a
	// recorder and demo mode a no-op. copy is the shared transient note.
	copier Copier
	copy   copyNote

	// The two chain intervals, one per self-armed cadence; the
	// per-half lastGood instants are the keeps-last-good bookkeeping
	// of §5: a failed half keeps its listing standing and the status
	// line ages it.
	sessionsInterval time.Duration
	attemptsInterval time.Duration
	sessionsLastGood time.Time
	attemptsLastGood time.Time

	view accessView // which listing the table renders

	sessionsList []core.UserSession // last good sessions round
	attemptsList []core.SSHAttempt  // last good attempts round

	table table.Model

	sessionsLoaded, attemptsLoaded bool
	sessionsErr, attemptsErr       error

	lastWidth int
}

// NewAccess builds the Users screen listing sessions through
// sessions and SSH attempts through attempts, rendering with th.
// All() passes the live collectors.System for both ports and both
// chain intervals; tests inject fakes (ARCHITECTURE.md §2: the UI
// consumes ports). A non-positive interval falls back to that chain's
// built-in §3 default. overrides are the screen's entries of the
// config's screen_keys section.
func NewAccess(sessions core.SessionLister, attempts core.SSHAttemptLister, th theme.Theme, sessionsInterval, attemptsInterval time.Duration,
	overrides map[string]string) Screen {
	return newAccess(sessions, attempts, th, sessionsInterval, attemptsInterval, overrides)
}

// newAccess is the concrete constructor; tests use it for white-box
// state assertions.
func newAccess(sessions core.SessionLister, attempts core.SSHAttemptLister, th theme.Theme, sessionsInterval, attemptsInterval time.Duration,
	overrides map[string]string) *access {
	if sessionsInterval <= 0 {
		sessionsInterval = defaultSessionsInterval
	}
	if attemptsInterval <= 0 {
		attemptsInterval = defaultAttemptsInterval
	}
	tbl := table.New(
		table.WithColumns(sessionsColumnsFor(80)),
		table.WithFocused(true),
		table.WithKeyMap(navKeyMap()),
		table.WithStyles(tableStyles(th)),
	)

	keys := defaultAccessKeys()
	_ = keys.apply(overrides)

	return &access{
		sessions:         sessions,
		attempts:         attempts,
		theme:            th,
		table:            tbl,
		keys:             keys,
		copier:           DefaultCopier,
		lastWidth:        -1,
		sessionsInterval: sessionsInterval,
		attemptsInterval: attemptsInterval,
	}
}

// sessionsColumnsFor lays out the sessions table for a given width;
// the FROM column absorbs whatever is left (37 fixed + 4 gutter cells).
// LOGIN AT needs 15: accessTimeLayout renders "Jan 02 15:04:05".
func sessionsColumnsFor(width int) []table.Column {
	from := width - 37 - 4
	if from < 8 {
		from = 8
	}
	return []table.Column{
		{Title: "USER", Width: 12},
		{Title: "TTY", Width: 10},
		{Title: "FROM", Width: from},
		{Title: "LOGIN AT", Width: 15},
	}
}

// attemptsColumnsFor lays out the attempts table for a given width;
// the SOURCE IP column absorbs what is left (35 fixed + 4 gutter cells) so
// a v6 address keeps room next to the fixed verdict column.
func attemptsColumnsFor(width int) []table.Column {
	ip := width - 35 - 4
	if ip < 8 {
		ip = 8
	}
	return []table.Column{
		{Title: "TIME", Width: 15},
		{Title: "USER", Width: 12},
		{Title: "SOURCE IP", Width: ip},
		{Title: "RESULT", Width: 8},
	}
}

// columnsFor returns the active view's column set.
func (s *access) columnsFor(width int) []table.Column {
	if s.view == accessAttempts {
		return attemptsColumnsFor(width)
	}
	return sessionsColumnsFor(width)
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (s *access) setCopier(copier Copier) {
	if copier != nil {
		s.copier = copier
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
func (s *access) SetTheme(th theme.Theme) {
	s.theme = th
	s.table.SetStyles(tableStyles(th))
}

// Init starts BOTH chains: the first sessions and attempts rounds
// collect immediately, and the two self-armed ticks schedule the
// next rounds of each cadence.
func (s *access) Init() tea.Cmd {
	return tea.Batch(s.collectSessions(), s.collectAttempts(), s.tickSessions(), s.tickAttempts())
}

// tickSessions schedules the next self-armed tick of the sessions
// chain on its configured cadence. The chain dies naturally while the
// screen is inactive — the router delivers sessionsTickMsg to the
// ACTIVE screen only, so nobody re-arms it — and Init restarts it on
// re-entry (§5's cancellable-on-switch story). tickAttempts below is
// its own chain: each cadence dies and revives independently of the
// other.
func (s *access) tickSessions() tea.Cmd {
	return tea.Tick(s.sessionsInterval, func(time.Time) tea.Msg {
		return sessionsTickMsg{}
	})
}

// tickAttempts schedules the next self-armed tick of the attempts
// chain on its configured cadence.
func (s *access) tickAttempts() tea.Cmd {
	return tea.Tick(s.attemptsInterval, func(time.Time) tea.Msg {
		return attemptsTickMsg{}
	})
}

// Update stores collection rounds and re-arms whichever cadence
// fired. The shell's global RefreshMsg (the 2 s cadence of the
// dashboard and processes screens) is deliberately ignored: the
// Users module runs its own two chains (ARCHITECTURE.md §3).
func (s *access) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case sessionsTickMsg:
		return s, tea.Batch(s.collectSessions(), s.tickSessions())
	case attemptsTickMsg:
		return s, tea.Batch(s.collectAttempts(), s.tickAttempts())
	case sessionsDataMsg:
		s.sessionsErr = msg.err
		if msg.err == nil {
			s.sessionsList = msg.sessions
			s.sessionsLoaded = true
			s.sessionsLastGood = time.Now()
		}
		s.reapply()
	case attemptsDataMsg:
		s.attemptsErr = msg.err
		if msg.err == nil {
			s.attemptsList = msg.attempts
			s.attemptsLoaded = true
			s.attemptsLastGood = time.Now()
		}
		s.reapply()
	case copyClearMsg:
		s.copy.clear(msg)
	}
	return s, nil
}

// collectSessions gathers the session listing asynchronously; the
// round rides back as one sessionsDataMsg.
func (s *access) collectSessions() tea.Cmd {
	return func() tea.Msg {
		sessions, err := s.sessions.Sessions()
		return sessionsDataMsg{sessions: sessions, err: err}
	}
}

// collectAttempts gathers the attempt listing asynchronously; the
// round rides back as one attemptsDataMsg.
func (s *access) collectAttempts() tea.Cmd {
	return func() tea.Msg {
		attempts, err := s.attempts.Attempts()
		return attemptsDataMsg{attempts: attempts, err: err}
	}
}

// UpdateKey applies the screen's keymap, which shadows the global
// one per key (ARCHITECTURE.md §6: q quits, ? helps, tab cycles —
// those still fall through; the view cycle is claimed here). The
// table's navigation bindings are claimed for the cursor; everything
// else falls through (§6 shadowing is per-key, not wholesale).
func (s *access) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	if key.Matches(msg, s.keys.CycleView) {
		s.cycleView()
		return s, nil, true
	}
	if key.Matches(msg, s.keys.Copy) {
		return s, s.copySelected(), true
	}
	return s.claimNav(msg)
}

// copySelected writes the cursor's row of the active view to the injected
// clipboard as one tab-separated line of full values and arms the transient
// note. An empty listing is a no-op.
func (s *access) copySelected() tea.Cmd {
	if s.view == accessAttempts {
		idx, ok := selectedIndex(s.table.Cursor(), len(s.attemptsList))
		if !ok {
			return nil
		}
		if s.copier != nil {
			s.copier(attemptCopyText(s.attemptsList[idx]))
		}
		return s.copy.arm()
	}
	idx, ok := selectedIndex(s.table.Cursor(), len(s.sessionsList))
	if !ok {
		return nil
	}
	if s.copier != nil {
		s.copier(sessionCopyText(s.sessionsList[idx]))
	}
	return s.copy.arm()
}

// sessionCopyText renders one session row as plain text in the table's
// column order, with the same timestamp layout as the cell.
func sessionCopyText(sess core.UserSession) string {
	return strings.Join([]string{
		sess.User,
		sess.TTY,
		sess.From,
		sess.LoginAt.Format(accessTimeLayout),
	}, "\t")
}

// attemptCopyText renders one attempt row as plain text in the table's
// column order, with the verdict spelled as the cell spells it.
func attemptCopyText(a core.SSHAttempt) string {
	verdict := "failed"
	if a.Success {
		verdict = "ok"
	}
	return strings.Join([]string{
		a.Time.Format(accessTimeLayout),
		a.User,
		a.SourceIP,
		verdict,
	}, "\t")
}

// claimNav offers the key to the table's navigation bindings only;
// every other key falls through to the global keymap (the §6
// per-key shadowing rule).
func (s *access) claimNav(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	km := s.table.KeyMap
	if !key.Matches(msg, km.LineUp, km.LineDown, km.PageUp, km.PageDown,
		km.HalfPageUp, km.HalfPageDown, km.GotoTop, km.GotoBottom) {
		return s, nil, false
	}
	var cmd tea.Cmd
	s.table, cmd = s.table.Update(msg)
	return s, cmd, true
}

// UpdateMouse handles the wheel and left clicks on the table: the
// wheel moves the selection by tableWheelStep rows, clamped at both
// ends, exactly the navigation the up/down keys offer; a left press
// selects the clicked table row. Events over the sidebar, the header,
// the status line below the table or the shell footer fall through to
// the shell.
func (s *access) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	event := tea.MouseEvent(msg)
	// The shell subtracts the sidebar width and the header row before
	// delivery, so events over them carry negative coordinates.
	if event.X < 0 || event.Y < 0 {
		return s, nil, false
	}
	if event.Action != tea.MouseActionPress {
		return s, nil, false
	}
	if s.lastWidth <= 0 {
		return s, nil, false
	}
	switch event.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		// The table owns the header plus its viewport rows; the status
		// line below it (and the shell footer past the pane) keep their
		// own rows, so a wheel there falls through.
		if event.Y > s.table.Height() {
			return s, nil, false
		}
		if event.Button == tea.MouseButtonWheelUp {
			s.scrollRows(-tableWheelStep)
		} else {
			s.scrollRows(tableWheelStep)
		}
		return s, nil, true
	}
	if event.Button != tea.MouseButtonLeft {
		return s, nil, false
	}
	row, ok := tableRowAt(s.table, s.columnsFor(s.lastWidth), event.X, event.Y)
	if !ok {
		return s, nil, false
	}
	// Move by the delta instead of SetCursor: the widget's SetCursor
	// recomputes the window around the new cursor, while the move methods
	// keep the visible window stable.
	if delta := row - s.table.Cursor(); delta > 0 {
		s.table.MoveDown(delta)
	} else if delta < 0 {
		s.table.MoveUp(-delta)
	}
	return s, nil, true
}

// scrollRows moves the selection by delta rows (positive down), clamped
// by the table widget. An empty listing ignores the move.
func (s *access) scrollRows(delta int) {
	if len(s.table.Rows()) == 0 {
		return
	}
	if delta > 0 {
		s.table.MoveDown(delta)
	} else {
		s.table.MoveUp(-delta)
	}
}

// cycleView advances the rendered listing: `v` walks sessions →
// attempts. Both views carry four columns, so a stale row can never
// out-arity the incoming column set — but the rows still clear
// before the swap and reapply() rebuilds them, the network screen's
// cycle shape, which keeps a future column count change from
// panicking on stale rows (m5a's SetColumns discovery).
func (s *access) cycleView() {
	if s.view == accessSessions {
		s.setView(accessAttempts)
	} else {
		s.setView(accessSessions)
	}
}

// setView swaps the rendered listing, clearing the old rows before the
// column swap and rebuilding them for the new view.
func (s *access) setView(v accessView) {
	if s.view == v {
		return
	}
	s.view = v
	s.table.SetRows(nil)                          // old-shaped rows must not meet the new columns
	s.table.SetColumns(s.columnsFor(s.lastWidth)) // safe on an empty table
	s.reapply()
}

// reapply re-derives the displayed rows of the ACTIVE view from its
// last round, keeping the cursor on the same row identity when that
// row survives the round — the whole session tuple, the whole
// attempt tuple; the network screen's cursor-keeping shape. The
// cursor can sit outside the view (an empty table parks bubbles'
// cursor at -1), so bounds-check before reading the identity row
// (m5a's discovery).
func (s *access) reapply() {
	if s.view == accessAttempts {
		var keep core.SSHAttempt
		if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.attemptsList) {
			keep = s.attemptsList[cursor]
		}
		s.table.SetRows(s.rowsFor(s.lastWidth))
		if idx := indexOfAttempt(s.attemptsList, keep); idx >= 0 {
			s.table.SetCursor(idx)
		} else {
			s.table.SetCursor(0)
		}
		anchorTableCursor(&s.table)
		return
	}
	var keep core.UserSession
	if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.sessionsList) {
		keep = s.sessionsList[cursor]
	}
	s.table.SetRows(s.rowsFor(s.lastWidth))
	if idx := indexOfSession(s.sessionsList, keep); idx >= 0 {
		s.table.SetCursor(idx)
	} else {
		s.table.SetCursor(0)
	}
	anchorTableCursor(&s.table)
}

// indexOfSession finds a session row by identity: the whole row —
// user, tty, from and login instant together name one session.
func indexOfSession(sessions []core.UserSession, keep core.UserSession) int {
	for i, sess := range sessions {
		if sess == keep {
			return i
		}
	}
	return -1
}

// indexOfAttempt finds an attempt row by identity: the whole row.
func indexOfAttempt(attempts []core.SSHAttempt, keep core.SSHAttempt) int {
	for i, a := range attempts {
		if a == keep {
			return i
		}
	}
	return -1
}

// sessionRowsFor renders sessions as table rows, clipped to their
// column widths. FROM passes the source's host field through —
// logind's RemoteHost or utmp's host field — ":0" seat logins and
// remote hosts alike, core.UserSession documents the shapes.
func sessionRowsFor(sessions []core.UserSession, width int) []table.Row {
	cols := sessionsColumnsFor(width)
	rows := make([]table.Row, 0, len(sessions))
	for _, sess := range sessions {
		rows = append(rows, table.Row{
			clip(sess.User, cols[0].Width),
			clip(sess.TTY, cols[1].Width),
			clip(sess.From, cols[2].Width),
			clip(sess.LoginAt.Format(accessTimeLayout), cols[3].Width),
		})
	}
	return rows
}

// attemptRowsFor renders attempts as table rows, clipped. The RESULT
// cell reads "ok" or "failed" as PLAIN text — an audit listing's
// verdict is the one column whose color carries meaning, but
// bubbles/table truncates every cell with runewidth.Truncate, which
// counts escape runes as display width, so a pre-styled value would be
// cut mid-sequence and the unterminated CSI would corrupt the rendered
// row. paintVerdicts colors the verdict after the widget renders
// instead; the failed count rides the status line.
func attemptRowsFor(attempts []core.SSHAttempt, width int) []table.Row {
	cols := attemptsColumnsFor(width)
	rows := make([]table.Row, 0, len(attempts))
	for _, a := range attempts {
		verdict := "failed"
		if a.Success {
			verdict = "ok"
		}
		rows = append(rows, table.Row{
			clip(a.Time.Format(accessTimeLayout), cols[0].Width),
			clip(a.User, cols[1].Width),
			clip(a.SourceIP, cols[2].Width),
			verdict,
		})
	}
	return rows
}

// paintVerdicts colorizes the RESULT column of a rendered attempts
// table: "ok" in the success role, "failed" in danger. The cells stay
// plain in the widget (see attemptRowsFor); see paintLastColumn for the
// post-render painting and its geometry guarantees.
func paintVerdicts(rendered string, cols []table.Column, th theme.Theme) string {
	return paintLastColumn(rendered, cols, func(label string) (lipgloss.Color, bool) {
		switch label {
		case "ok":
			return verdictColor(true, th), true
		case "failed":
			return verdictColor(false, th), true
		}
		return "", false
	})
}

// verdictColor maps an attempt's outcome to its role: success for an
// accepted login, danger for a failed one.
func verdictColor(success bool, th theme.Theme) lipgloss.Color {
	if success {
		return th.Success
	}
	return th.Danger
}

// rowsFor renders the active view's rows.
func (s *access) rowsFor(width int) []table.Row {
	if s.view == accessAttempts {
		return attemptRowsFor(s.attemptsList, width)
	}
	return sessionRowsFor(s.sessionsList, width)
}

// Title implements Screen.
func (s *access) Title() string { return "Users" }

// Hints implements Screen: the access keymap as the help overlay
// shows it below the global section. The navigation keys are listed
// because the screen claims them — the help overlay is where the
// user learns why up/down move the table here and the sidebar
// elsewhere (the logs screen's convention); they remain built-in and
// are not configurable through screen_keys.
func (s *access) Hints() []key.Binding {
	return append(s.keys.hints(),
		key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "move")),
		key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "page")),
	)
}

// View renders the active table with a status line (the network
// screen's shape: table, then the active view's footer).
func (s *access) View(width, height int) string {
	if width != s.lastWidth {
		s.lastWidth = width
		s.table.SetColumns(s.columnsFor(width))
		s.table.SetWidth(width)
		// Column widths changed: the rows must be reclipped.
		s.table.SetRows(s.rowsFor(s.lastWidth))
	}

	body := height - 1 // status line
	if body > 0 && s.table.Height() != body-1 {
		s.table.SetHeight(body)
		anchorTableCursor(&s.table)
	}

	muted := lipgloss.NewStyle().Foreground(s.theme.Muted)
	danger := lipgloss.NewStyle().Foreground(s.theme.Danger)

	tableView := s.table.View()
	if s.view == accessAttempts {
		// The RESULT cells reach the widget plain; the verdict color is
		// painted over the rendered table (attemptRowsFor).
		tableView = paintVerdicts(tableView, s.columnsFor(s.lastWidth), s.theme)
	}

	lines := []string{tableView, s.statusLine(muted, danger)}

	// The table renders its own rows; the status line is plain, so the
	// composed height matches body+1 by construction.
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// statusLine composes the one-line footer: the ACTIVE view's
// collection error first — with the muted age of that half's listing
// still on screen while it stays (§5's keeps-last-good state) — its
// muted collecting state until the first round lands, else the view's
// summary. Each view reads its own half's state — a failed sessions
// round never blanks the attempts listing (§5). A zero-attempts round
// appends a source hint: the attempts chain reads the journal, then
// auth.log/secure, then wtmp — so an empty listing on a busy host
// usually means the reader cannot see the journal (a reader outside
// the systemd-journal or adm group sees only their own session's
// entries, probed live with NO error) or the host records auth
// somewhere else. A quiet host sees the same hint, the imprecision the
// logs screen accepts for its empty buffer. The failed count wears
// danger when failures exist, muted at zero — the services screen's
// callout rule.
func (s *access) statusLine(muted, danger lipgloss.Style) string {
	if s.view == accessAttempts {
		if s.attemptsErr != nil {
			return appendCopyNote(errStatus(s.attemptsErr, s.attemptsLastGood, muted, danger), s.copy.status, muted)
		}
		if !s.attemptsLoaded {
			return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
		}
		failed := 0
		for _, a := range s.attemptsList {
			if !a.Success {
				failed++
			}
		}
		failedNote := fmt.Sprintf("%d failed", failed)
		if failed > 0 {
			failedNote = danger.Render(failedNote)
		} else {
			failedNote = muted.Render(failedNote)
		}
		parts := []string{
			muted.Render(fmt.Sprintf("%d attempts", len(s.attemptsList))),
			failedNote,
		}
		if len(s.attemptsList) == 0 {
			parts = append(parts, muted.Render("no SSH attempts in journal, auth log or wtmp"))
		}
		return appendCopyNote(strings.Join(parts, " · "), s.copy.status, muted)
	}

	if s.sessionsErr != nil {
		return appendCopyNote(errStatus(s.sessionsErr, s.sessionsLastGood, muted, danger), s.copy.status, muted)
	}
	if !s.sessionsLoaded {
		return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
	}
	return appendCopyNote(muted.Render(fmt.Sprintf("%d sessions", len(s.sessionsList))), s.copy.status, muted)
}

// FocusAttention lands the Users screen on the attempts behind a
// dashboard attention row (ARCHITECTURE.md §3/§6): the sessions view is
// not where the failed logins live, so the attempts view comes back with
// its first row selected.
func (s *access) FocusAttention(kind AttentionKind) {
	if kind != AttentionSSHAttempts {
		return
	}
	s.setView(accessAttempts)
	s.table.SetCursor(0)
	anchorTableCursor(&s.table)
}

var _ AttentionFocuser = (*access)(nil)
