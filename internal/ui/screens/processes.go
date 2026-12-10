package screens

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/confirm"
	"github.com/felipecastillo-b/serverctl/internal/ui/format"
	"github.com/felipecastillo-b/serverctl/internal/ui/input"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// processesDataMsg carries one collection round: the full process listing
// with CPU percentages already computed, or the error that killed it.
type processesDataMsg struct {
	procs []core.Process
	err   error
}

// sortKey names the column the table is ordered by.
type sortKey int

const (
	sortCPU sortKey = iota
	sortMem
	sortPID
	sortName
)

func (s sortKey) String() string {
	switch s {
	case sortMem:
		return "mem"
	case sortPID:
		return "pid"
	case sortName:
		return "name"
	default:
		return "cpu"
	}
}

// processKeys holds the configurable actions of the processes screen.
type processKeys struct {
	Enter, Term, Kill, SortCPU, SortMem, SortPID, SortName, Filter, Copy key.Binding
}

// defaultProcessKeys returns the built-in processes bindings.
func defaultProcessKeys() processKeys {
	return processKeys{
		Enter:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open detail")),
		Term:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "send TERM")),
		Kill:     key.NewBinding(key.WithKeys("k"), key.WithHelp("k", "send KILL")),
		SortCPU:  key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "sort by cpu")),
		SortMem:  key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "sort by mem")),
		SortPID:  key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "sort by pid")),
		SortName: key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "sort by name")),
		Filter:   key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Copy:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy row")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *processKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"enter":     &k.Enter,
		"term":      &k.Term,
		"kill":      &k.Kill,
		"sort_cpu":  &k.SortCPU,
		"sort_mem":  &k.SortMem,
		"sort_pid":  &k.SortPID,
		"sort_name": &k.SortName,
		"filter":    &k.Filter,
		"copy":      &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *processKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "processes", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "processes", action)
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
func (k *processKeys) hints() []key.Binding {
	return []key.Binding{
		k.Enter, k.Copy, k.Term, k.Kill, k.SortCPU, k.SortMem, k.SortPID, k.SortName, k.Filter,
	}
}

// processes is the live process table screen: sort, filter and confirmation
// gated signals over the /proc listing collected by m3a.
type processes struct {
	sys    ProcessSource
	theme  theme.Theme
	sender SignalSender
	// audit records the modal decisions the action backend cannot see.
	// Production defaults to actions.Record; demo injects a no-op.
	audit   AuditRecorder
	tracker collectors.ProcessTracker
	keys    processKeys

	// copier writes the selected row to the clipboard; tests inject a
	// recorder and demo mode a no-op. copy is the shared transient note.
	copier Copier
	copy   copyNote

	procs []core.Process // last collected listing, CpuPct filled
	view  []core.Process // sorted and filtered slice backing the table
	table table.Model

	modal     confirm.Model
	modalOpen bool
	modalPID  int
	modalSig  actions.ProcessSignal
	modalName string

	filter    textinput.Model
	filtering bool

	sortKey sortKey
	desc    bool

	status     string
	collectErr error
	loaded     bool
	// lastGood is the instant of the last successful round, the
	// keeps-last-good bookkeeping of §5: a failed round keeps the
	// listing standing and the status line ages it.
	lastGood time.Time
	// now is the screen's clock for the START column: the table shows a
	// wall-clock time for today's processes and a date for older ones.
	// Production defaults to time.Now; demo mode pins it for
	// deterministic renders.
	now func() time.Time

	lastWidth int
}

// NewProcesses builds the processes screen collecting from sys, rendering
// with th and delivering signals through sender. overrides are the screen's
// entries of the config's screen_keys section.
func NewProcesses(sys ProcessSource, th theme.Theme, sender SignalSender, overrides map[string]string) Screen {
	return newProcesses(sys, th, sender, overrides)
}

// newProcesses is the concrete constructor; tests use it for white-box
// state assertions.
func newProcesses(sys ProcessSource, th theme.Theme, sender SignalSender,
	overrides map[string]string) *processes {
	filter := input.NewFilter(th)
	filter.Prompt = "/"
	filter.CharLimit = 64
	filter.Width = 30

	tbl := table.New(
		table.WithColumns(columnsFor(80)),
		table.WithFocused(true),
		table.WithKeyMap(navKeyMap()),
		table.WithStyles(tableStyles(th)),
	)

	keys := defaultProcessKeys()
	_ = keys.apply(overrides)

	return &processes{
		sys:    sys,
		theme:  th,
		sender: sender,
		audit:  actions.Record,
		now:    time.Now,
		table:  tbl,
		filter: filter,
		keys:   keys,
		copier: DefaultCopier,
		// CPU is the natural first sort of a process monitor, best first.
		sortKey:   sortCPU,
		desc:      true,
		lastWidth: -1,
	}
}

// setAudit replaces the audit sink; All uses it to install the demo no-op.
func (p *processes) setAudit(audit AuditRecorder) {
	if audit != nil {
		p.audit = audit
	}
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (p *processes) setCopier(copier Copier) {
	if copier != nil {
		p.copier = copier
	}
}

// recordAudit writes one modal decision, falling back to the live sink when
// a zero-value screen has no injected recorder.
func (p *processes) recordAudit(action, target, result, detail string) error {
	if p.audit == nil {
		return actions.Record(action, target, result, detail)
	}
	return p.audit(action, target, result, detail)
}

// navKeyMap narrows the table to pure navigation keys: the screen claims
// every other binding (t/k signals, c/m/p/n sorts, / filter) before the
// table sees a key, and the table's upstream defaults would shadow the
// global k/j sidebar keys behind navigation nobody asked for here.
func navKeyMap() table.KeyMap {
	return table.KeyMap{
		LineUp:       key.NewBinding(key.WithKeys("up")),
		LineDown:     key.NewBinding(key.WithKeys("down")),
		PageUp:       key.NewBinding(key.WithKeys("pgup")),
		PageDown:     key.NewBinding(key.WithKeys("pgdown", " ")),
		HalfPageUp:   key.NewBinding(key.WithKeys("ctrl+u")),
		HalfPageDown: key.NewBinding(key.WithKeys("ctrl+d")),
		GotoTop:      key.NewBinding(key.WithKeys("home")),
		GotoBottom:   key.NewBinding(key.WithKeys("end")),
	}
}

// Fixed column widths of the processes table. MEM must fit the widest
// format.Bytes value a process can carry ("1023.9 GiB", ten cells) or the
// unit would be clipped off; CPU% fits "100.0"; PID fits Linux's
// seven-digit maximum. columnGutter is the one-cell right padding
// table.Styles.Cell adds to every cell.
const (
	cpuColumnWidth   = 6
	memColumnWidth   = 10
	userColumnWidth  = 10
	startColumnWidth = 6
	pidColumnWidth   = 7
	columnGutter     = 6
)

// columnsFor lays out the table for a given width; the NAME column absorbs
// whatever is left so the header and the selected-row bar span the whole
// pane instead of stopping short of its right edge. Below 46 cells the
// fixed columns no longer fit; NAME still floors at one cell so the table
// degrades by clipping at the right edge instead of overflowing earlier.
func columnsFor(width int) []table.Column {
	name := width - (cpuColumnWidth + memColumnWidth + userColumnWidth +
		startColumnWidth + pidColumnWidth) - columnGutter
	if name < 1 {
		name = 1
	}
	return []table.Column{
		{Title: rightAlign("CPU%", cpuColumnWidth), Width: cpuColumnWidth},
		{Title: rightAlign("MEM", memColumnWidth), Width: memColumnWidth},
		{Title: "USER", Width: userColumnWidth},
		{Title: "START", Width: startColumnWidth},
		{Title: rightAlign("PID", pidColumnWidth), Width: pidColumnWidth},
		{Title: "NAME", Width: name},
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
func (p *processes) SetTheme(th theme.Theme) {
	p.theme = th
	p.table.SetStyles(tableStyles(th))
}

// Init collects the first round immediately.
func (p *processes) Init() tea.Cmd { return p.collect() }

// Update stores collection rounds and signal outcomes.
func (p *processes) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case RefreshMsg:
		return p, p.collect()
	case processesDataMsg:
		if msg.err != nil {
			p.collectErr = msg.err
		} else {
			p.collectErr = nil
			p.procs = msg.procs
			p.loaded = true
			p.lastGood = time.Now()
		}
		p.reapply()
	case ProcessSignalResultMsg:
		switch {
		case msg.Err != nil:
			p.status = fmt.Sprintf("%s pid %d failed: %v", msg.Signal, msg.PID, msg.Err)
		case msg.Cancelled:
			p.status = "cancelled"
		default:
			p.status = fmt.Sprintf("%s sent to pid %d", msg.Signal, msg.PID)
		}
	case copyClearMsg:
		p.copy.clear(msg)
	}
	return p, nil
}

// collect gathers the listing and the machine's total jiffies
// asynchronously; the tracker turns both into live CPU percentages.
func (p *processes) collect() tea.Cmd {
	return func() tea.Msg {
		var msg processesDataMsg
		procs, err := p.sys.Processes()
		if err != nil {
			msg.err = err
			return msg
		}
		agg, _, err := p.sys.CPUStats()
		if err != nil {
			msg.err = err
			return msg
		}
		msg.procs = p.tracker.Refresh(procs, agg.Total())
		return msg
	}
}

// UpdateKey applies the screen's keymap, which shadows the global one
// (ARCHITECTURE.md §6). Modal and filter modes are exclusive: while open
// they consume every key.
func (p *processes) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	if p.modalOpen {
		p.modal.UpdateKey(msg)
		return p, p.resolveModal(), true
	}
	if p.filtering {
		switch msg.String() {
		case "esc", "enter":
			p.filtering = false
			p.filter.Blur()
			return p, nil, true
		}
		var cmd tea.Cmd
		p.filter, cmd = p.filter.Update(msg)
		p.reapply()
		return p, cmd, true
	}

	switch {
	case key.Matches(msg, p.keys.Enter):
		return p, p.openDetail(), true
	case key.Matches(msg, p.keys.Copy):
		return p, p.copySelected(), true
	case key.Matches(msg, p.keys.Filter):
		p.filtering = true
		p.filter.Focus()
		return p, nil, true
	case key.Matches(msg, p.keys.Term):
		return p, p.requestSignal(actions.SignalTerm), true
	case key.Matches(msg, p.keys.Kill):
		return p, p.requestSignal(actions.SignalKill), true
	case key.Matches(msg, p.keys.SortCPU):
		p.applySort(sortCPU)
	case key.Matches(msg, p.keys.SortMem):
		p.applySort(sortMem)
	case key.Matches(msg, p.keys.SortPID):
		p.applySort(sortPID)
	case key.Matches(msg, p.keys.SortName):
		p.applySort(sortName)
	default:
		// Only the navigation keys the table actually consumes are
		// claimed; every other key falls through to the global keymap
		// (q quits, ? helps, tab cycles — ARCHITECTURE.md §6 shadowing
		// is per-key, not wholesale).
		km := p.table.KeyMap
		if !key.Matches(msg, km.LineUp, km.LineDown, km.PageUp, km.PageDown,
			km.HalfPageUp, km.HalfPageDown, km.GotoTop, km.GotoBottom) {
			return p, nil, false
		}
		var cmd tea.Cmd
		p.table, cmd = p.table.Update(msg)
		return p, cmd, true
	}
	return p, nil, true
}

// UpdateMouse routes presses to the open confirmation modal, then handles
// the wheel and left clicks on the table. The wheel moves the selection by
// tableWheelStep rows, clamped at both ends, exactly the navigation the
// arrow keys offer; a left press selects the clicked row. Clicks outside
// the table and events over the sidebar or header fall through to the
// shell. An open modal swallows every event.
func (p *processes) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	if p.modalOpen {
		p.modal.UpdateMouse(msg)
		return p, p.resolveModal(), true
	}

	event := tea.MouseEvent(msg)
	// The shell subtracts the sidebar width and the header row before
	// delivery, so events over them carry negative coordinates.
	if event.X < 0 || event.Y < 0 {
		return p, nil, false
	}
	if event.Action != tea.MouseActionPress {
		return p, nil, false
	}
	if p.lastWidth <= 0 {
		return p, nil, false
	}
	switch event.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		// The table owns the header plus its viewport rows; the filter
		// and status lines below it (and the shell footer past the
		// pane) keep their own rows, so a wheel there falls through.
		if event.Y > p.table.Height() {
			return p, nil, false
		}
		if event.Button == tea.MouseButtonWheelUp {
			p.scrollRows(-tableWheelStep)
		} else {
			p.scrollRows(tableWheelStep)
		}
		return p, nil, true
	}
	if event.Button != tea.MouseButtonLeft {
		return p, nil, false
	}
	row, ok := tableRowAt(p.table, columnsFor(p.lastWidth), event.X, event.Y)
	if !ok {
		return p, nil, false
	}
	// Move by the delta instead of SetCursor: the widget's SetCursor
	// recomputes the window around the new cursor, while the move methods
	// keep the visible window stable.
	if delta := row - p.table.Cursor(); delta > 0 {
		p.table.MoveDown(delta)
	} else if delta < 0 {
		p.table.MoveUp(-delta)
	}
	return p, nil, true
}

// scrollRows moves the selection by delta rows (positive down), clamped by
// the table widget. An empty listing ignores the move.
func (p *processes) scrollRows(delta int) {
	if len(p.view) == 0 {
		return
	}
	if delta > 0 {
		p.table.MoveDown(delta)
	} else {
		p.table.MoveUp(-delta)
	}
}

// requestSignal opens the §7 confirmation modal for sig on the selected
// process.
func (p *processes) requestSignal(sig actions.ProcessSignal) tea.Cmd {
	if len(p.view) == 0 {
		p.status = "no process selected"
		return nil
	}
	row := p.view[p.table.Cursor()]
	p.modal.Reset(fmt.Sprintf("Send %s to pid %d (%s)?", sig, row.PID, row.Name))
	p.modalOpen = true
	p.modalPID = row.PID
	p.modalSig = sig
	p.modalName = row.Name
	p.status = ""
	return nil
}

// copySelected writes the cursor's row to the injected clipboard as one
// tab-separated line of full values and arms the transient note. An empty
// listing is a no-op: there is nothing to copy and no feedback to show.
func (p *processes) copySelected() tea.Cmd {
	idx, ok := selectedIndex(p.table.Cursor(), len(p.view))
	if !ok {
		return nil
	}
	if p.copier != nil {
		p.copier(processCopyText(p.view[idx], p.now()))
	}
	return p.copy.arm()
}

// processCopyText renders one process row as plain text in the table's
// column order. Values keep full fidelity: no display padding and no
// ellipsis clipping, so a narrow terminal never truncates the clipboard.
func processCopyText(proc core.Process, now time.Time) string {
	return strings.Join([]string{
		fmt.Sprintf("%.1f", proc.CpuPct),
		format.Bytes(proc.RSS),
		proc.User,
		startAt(proc.StartTime, now),
		strconv.Itoa(proc.PID),
		proc.Name,
	}, "\t")
}

// openDetail emits the static detail for the cursor's process.
func (p *processes) openDetail() tea.Cmd {
	if len(p.view) == 0 {
		p.status = "no process selected"
		return nil
	}
	row := p.view[p.table.Cursor()]
	started := "unknown"
	if !row.StartTime.IsZero() {
		started = row.StartTime.Format("2006-01-02 15:04:05")
	}
	command := row.Cmdline
	if command == "" {
		command = row.Name
	}
	fields := [][2]string{
		{"PID", strconv.Itoa(row.PID)},
		{"Parent", strconv.Itoa(row.PPID)},
		{"User", row.User},
		{"State", string(row.State)},
		{"CPU", fmt.Sprintf("%.1f%%", row.CpuPct)},
		{"Memory", format.Bytes(row.RSS)},
		{"Started", started},
		{"Command", command},
	}
	title := fmt.Sprintf("Process %d (%s)", row.PID, row.Name)
	lines := renderDetailFields(fields)
	return func() tea.Msg {
		return OpenDetailMsg{Title: title, Lines: lines}
	}
}

// resolveModal closes the modal once decided and dispatches the confirmed
// signal. The screen records the modal states the backend cannot see
// (confirmed and denied); actions.Actor audits the executed/failed outcome
// of the delivery itself (ARCHITECTURE.md §7).
func (p *processes) resolveModal() tea.Cmd {
	switch p.modal.Decision() {
	case confirm.Confirmed:
		pid, sig, name := p.modalPID, p.modalSig, p.modalName
		p.modalOpen = false
		target := fmt.Sprintf("pid %d (%s)", pid, name)
		if err := p.recordAudit("process.signal", target, "confirmed", ""); err != nil {
			p.status = fmt.Sprintf("%s pid %d failed: %v", sig, pid, err)
			return nil
		}
		return p.signal(pid, sig)
	case confirm.Denied:
		p.modalOpen = false
		p.status = "cancelled"
		if err := p.recordAudit("process.signal",
			fmt.Sprintf("pid %d (%s)", p.modalPID, p.modalName), "denied", ""); err != nil {
			p.status = fmt.Sprintf("cancelled (audit failed: %v)", err)
		}
	}
	return nil
}

// signal delivers the whitelisted action asynchronously; the outcome rides
// back as a ProcessSignalResultMsg for the status line.
func (p *processes) signal(pid int, sig actions.ProcessSignal) tea.Cmd {
	return func() tea.Msg {
		return ProcessSignalResultMsg{PID: pid, Signal: sig, Err: p.sender.Signal(pid, sig)}
	}
}

// applySort switches the sort column, flipping the direction when the
// same key repeats. A sort is a new question about the listing, so the
// cursor returns to the first row of the new order: sorting by CPU lands
// on the biggest consumer instead of staying on a process carried over
// from the previous order.
func (p *processes) applySort(k sortKey) {
	if p.sortKey == k {
		p.desc = !p.desc
	} else {
		p.sortKey = k
		p.desc = k == sortCPU || k == sortMem // best first; pid/name ascend
	}
	p.reapply()
	if len(p.view) > 0 {
		// SetCursor(0) recomputes the widget's window around the new
		// first row and anchorTableCursor normalizes its private offset,
		// so a cursor that sat deep in the previous order cannot leave
		// the new first row scrolled out of view.
		p.table.SetCursor(0)
		anchorTableCursor(&p.table)
	}
}

// reapply re-derives the displayed rows from the current listing, filter
// and sort, keeping the cursor on the same process when possible.
func (p *processes) reapply() {
	pid := 0
	if len(p.view) > 0 {
		pid = p.view[p.table.Cursor()].PID
	}

	p.view = p.filterAndSort()
	p.table.SetRows(rowsForAt(p.view, p.lastWidth, p.now))
	if idx := indexOfPID(p.view, pid); idx >= 0 {
		p.table.SetCursor(idx)
	} else {
		p.table.SetCursor(0)
	}
	anchorTableCursor(&p.table)
}

// filterAndSort applies the filter query to the collected listing and
// sorts the survivors by the active column.
func (p *processes) filterAndSort() []core.Process {
	query := strings.ToLower(strings.TrimSpace(p.filter.Value()))
	out := make([]core.Process, 0, len(p.procs))
	for _, proc := range p.procs {
		if query != "" &&
			!strings.Contains(strings.ToLower(proc.Name), query) &&
			!strings.Contains(strings.ToLower(proc.User), query) &&
			!strings.Contains(strings.ToLower(proc.Cmdline), query) &&
			!strings.Contains(strconv.Itoa(proc.PID), query) {
			continue
		}
		out = append(out, proc)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := func() bool {
			switch p.sortKey {
			case sortMem:
				return a.RSS < b.RSS
			case sortPID:
				return a.PID < b.PID
			case sortName:
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			default:
				return a.CpuPct < b.CpuPct
			}
		}()
		if p.desc {
			return !less && !equalRank(a, b, p.sortKey)
		}
		return less
	})
	return out
}

// equalRank reports whether two processes tie on the active sort column;
// stable order keeps the PID order of the listing for ties.
func equalRank(a, b core.Process, k sortKey) bool {
	switch k {
	case sortMem:
		return a.RSS == b.RSS
	case sortPID:
		return a.PID == b.PID
	case sortName:
		return strings.EqualFold(a.Name, b.Name)
	default:
		return a.CpuPct == b.CpuPct
	}
}

func indexOfPID(procs []core.Process, pid int) int {
	for i, proc := range procs {
		if proc.PID == pid {
			return i
		}
	}
	return -1
}

// rowsFor renders the displayed processes as table rows clipped to their
// column widths so alignment never breaks on long names. The numeric
// columns are right-aligned so magnitudes line up by digit position.
func rowsFor(procs []core.Process, width int) []table.Row {
	return rowsForAt(procs, width, time.Now)
}

// rowsForAt is rowsFor with the screen's clock for the START column.
func rowsForAt(procs []core.Process, width int, now func() time.Time) []table.Row {
	cols := columnsFor(width)
	rows := make([]table.Row, 0, len(procs))
	for _, proc := range procs {
		rows = append(rows, table.Row{
			rightAlign(fmt.Sprintf("%.1f", proc.CpuPct), cols[0].Width),
			rightAlign(clip(format.Bytes(proc.RSS), cols[1].Width), cols[1].Width),
			clip(proc.User, cols[2].Width),
			startAt(proc.StartTime, now()),
			rightAlign(strconv.Itoa(proc.PID), cols[4].Width),
			clip(proc.Name, cols[5].Width),
		})
	}
	return rows
}

// rightAlign pads s on the left to n cells. It targets the numeric cells
// (CPU%, MEM, PID), which are ASCII, so len counts cells; the text
// columns stay left-aligned and clip instead.
func rightAlign(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return strings.Repeat(" ", n-len(s)) + s
}

// clip truncates s to at most n display cells, marking the cut with an
// ellipsis. It is grapheme- and width-aware: slicing bytes would split a
// multi-byte rune, and counting runes would mismeasure wide characters,
// breaking both the column alignment and the mouse hit-test that matches
// rendered rows against these exact values.
func clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	return ansi.Truncate(s, n, "…")
}

// startAt renders a process start time compactly: clock time today, date
// otherwise.
func startAt(t, now time.Time) string {
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Jan02")
}

// Title implements Screen.
func (p *processes) Title() string { return "Processes" }

// SignalTarget implements SignalTargeter: it reports the cursor's process
// so the shell can offer palette signal actions for the selected row.
func (p *processes) SignalTarget() (SignalTarget, bool) {
	if len(p.view) == 0 {
		return SignalTarget{}, false
	}
	row := p.view[p.table.Cursor()]
	return SignalTarget{PID: row.PID, Name: row.Name}, true
}

// Hints implements Screen: the processes keymap as the help overlay shows
// it below the global section.
func (p *processes) Hints() []key.Binding {
	return p.keys.hints()
}

// View renders the table with a filter line and a status line, or the
// confirmation modal when one is open.
func (p *processes) View(width, height int) string {
	if p.modalOpen {
		return p.modal.View(width, height)
	}

	if width != p.lastWidth {
		p.lastWidth = width
		p.table.SetColumns(columnsFor(width))
		p.table.SetWidth(width)
		// Column widths changed: the rows must be reclipped.
		p.table.SetRows(rowsForAt(p.view, width, p.now))
	}

	body := height - 1 // status line
	if p.filtering {
		body--
	}
	if body > 0 && p.table.Height() != body-1 {
		p.table.SetHeight(body)
		anchorTableCursor(&p.table)
	}

	muted := lipgloss.NewStyle().Foreground(p.theme.Muted)
	danger := lipgloss.NewStyle().Foreground(p.theme.Danger)

	tableView := p.table.View()
	if p.loaded && len(p.view) == 0 && body > 1 {
		tableView = emptyTableView(tableView, body, p.emptyMessage(), width, muted)
	}

	lines := []string{tableView}
	if p.filtering {
		lines = append(lines, p.filter.View())
	}
	lines = append(lines, p.statusLine(muted, danger))

	// The table renders its own rows; the status line is plain, so the
	// composed height matches body+2 by construction.
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// emptyMessage names why the table is empty: no round listed any process,
// or the active filter kept none.
func (p *processes) emptyMessage() string {
	if q := strings.TrimSpace(p.filter.Value()); q != "" {
		return fmt.Sprintf("no processes match %q", q)
	}
	return "no processes collected"
}

// statusLine composes the one-line footer: the collection error
// first — with the muted age of the listing still on screen while it
// stays (§5's keeps-last-good state) — the muted collecting state until
// the first round lands, else the listing summary plus the last action
// outcome. The active sort and an active filter carry the theme's state
// tones so they read at a glance amid the muted summary.
func (p *processes) statusLine(muted, danger lipgloss.Style) string {
	if p.collectErr != nil {
		return appendCopyNote(errStatus(p.collectErr, p.lastGood, muted, danger), p.copy.status, muted)
	}
	if !p.loaded {
		return appendCopyNote(loadingStatus(muted), p.copy.status, muted)
	}
	sortTone := lipgloss.NewStyle().Foreground(p.theme.Secondary)
	filterTone := lipgloss.NewStyle().Foreground(p.theme.Accent)
	parts := []string{
		muted.Render(fmt.Sprintf("%d processes", len(p.view))),
		sortTone.Render(fmt.Sprintf("sort %s %s", p.sortKey, sortArrow(p.desc))),
	}
	if q := strings.TrimSpace(p.filter.Value()); q != "" {
		parts = append(parts, filterTone.Render(fmt.Sprintf("filter %q", q)))
	}
	if p.status != "" {
		parts = append(parts, muted.Render(p.status))
	}
	return appendCopyNote(strings.Join(parts, " · "), p.copy.status, muted)
}

func sortArrow(desc bool) string {
	if desc {
		return "↓"
	}
	return "↑"
}
