package screens

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/confirm"
	"github.com/felipecastillo-b/serverctl/internal/ui/input"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// defaultServicesInterval is the Services refresh cadence of
// ARCHITECTURE.md §3: 5 s, deliberately slower than the shell-wide 2 s
// RefreshMsg that drives the dashboard and processes screens — unit
// churn is rare and a D-Bus round is not free. It is the built-in
// default the config `intervals.services` override replaces.
const defaultServicesInterval = 5 * time.Second

// servicesTickMsg re-arms one round of the screen's own cadence.
type servicesTickMsg struct{}

// unitsDataMsg carries one collection round: the loaded unit listing or
// the error that killed it.
type unitsDataMsg struct {
	services []core.Service
	err      error
}

// Short aliases for the exported lifecycle verbs: the screen and its
// tests read better with the lower-case names, and the contract itself
// lives in screens.go next to the process signal contract.
const (
	unitStart   = UnitStart
	unitStop    = UnitStop
	unitRestart = UnitRestart
)

// Action is the audit name of the verb — the same "service.*" namespace
// m4a's Actor writes its executed/failed entries under (§7).
func (v UnitAction) Action() string { return "service." + string(v) }

// past is the completed-tense word for the status line.
func (v UnitAction) past() string {
	switch v {
	case unitStop:
		return "stopped"
	case unitRestart:
		return "restarted"
	default:
		return "started"
	}
}

// Question is the §7 confirmation prompt for the verb. Only stop and
// restart are gated — starting a unit is not destructive — but the
// mapping keeps the full verb set honest.
func (v UnitAction) Question(name string) string {
	switch v {
	case unitStop:
		return fmt.Sprintf("Stop unit %s?", name)
	case unitRestart:
		return fmt.Sprintf("Restart unit %s?", name)
	default:
		return fmt.Sprintf("Start unit %s?", name)
	}
}

// unitSortKey names the column the units table is ordered by.
type unitSortKey int

const (
	// unitSortActive is the default: attentionRank's ladder — failures
	// first, then mid-transition units, then the healthy ones.
	unitSortActive unitSortKey = iota
	unitSortName
)

func (k unitSortKey) String() string {
	switch k {
	case unitSortName:
		return "name"
	default:
		return "active"
	}
}

// servicesKeys holds the configurable actions of the services screen.
type servicesKeys struct {
	Enter, Filter, Start, Stop, Restart, SortName, SortActive, Copy key.Binding
}

// defaultServicesKeys returns the built-in services bindings.
func defaultServicesKeys() servicesKeys {
	return servicesKeys{
		Enter:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open detail")),
		Filter:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Start:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start")),
		Stop:       key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "stop")),
		Restart:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restart")),
		SortName:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "sort by name")),
		SortActive: key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "sort by state")),
		Copy:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy row")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *servicesKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"enter":       &k.Enter,
		"filter":      &k.Filter,
		"start":       &k.Start,
		"stop":        &k.Stop,
		"restart":     &k.Restart,
		"sort_name":   &k.SortName,
		"sort_active": &k.SortActive,
		"copy":        &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *servicesKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "services", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "services", action)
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
func (k *servicesKeys) hints() []key.Binding {
	return []key.Binding{
		k.Enter, k.Copy, k.Start, k.Stop, k.Restart, k.SortName, k.SortActive, k.Filter,
	}
}

// services is the systemd units screen: the .service listing collected
// by m4a's collector with sort, filter and §7-gated lifecycle verbs.
type services struct {
	lister  core.UnitLister
	manager core.UnitManager
	theme   theme.Theme
	// audit records the modal decisions the action backend cannot see.
	// Production defaults to actions.Record; demo injects a no-op.
	audit AuditRecorder

	keys servicesKeys

	// copier writes the selected row to the clipboard; tests inject a
	// recorder and demo mode a no-op. copy is the shared transient note.
	copier Copier
	copy   copyNote

	// preflight is the optional advisory authorization check. Nil means
	// the manager has no preflight implementation, so actions dispatch
	// exactly as before.
	preflight func(UnitAction, string) *actions.PreflightWarning

	// interval is the screen's own refresh cadence; lastGood is the
	// instant of its last successful round, the keeps-last-good
	// bookkeeping of §5: a failed round keeps the listing standing and
	// the status line ages it.
	interval time.Duration
	lastGood time.Time

	units []core.Service // last collected listing
	view  []core.Service // sorted and filtered slice backing the table
	table table.Model

	modal     confirm.Model
	modalOpen bool
	modalVerb UnitAction // verb pending on the modal, with its target unit
	modalUnit string

	filter    textinput.Model
	filtering bool

	sortKey unitSortKey
	desc    bool

	status     string
	collectErr error
	loaded     bool

	lastWidth int
}

// NewServices builds the services screen listing units through lister,
// rendering with th and running lifecycle verbs through manager. All()
// passes the live collectors.System, actions.Actor{} and the resolved
// services cadence; tests inject fakes (ARCHITECTURE.md §4: actions is
// the only mutating layer). A non-positive interval falls back to the
// built-in §3 default. overrides are the screen's entries of the
// config's screen_keys section.
func NewServices(lister core.UnitLister, th theme.Theme, manager core.UnitManager,
	interval time.Duration, overrides map[string]string) Screen {
	return newServices(lister, th, manager, interval, overrides)
}

// newServices is the concrete constructor; tests use it for white-box
// state assertions.
func newServices(lister core.UnitLister, th theme.Theme, manager core.UnitManager,
	interval time.Duration, overrides map[string]string) *services {
	if interval <= 0 {
		interval = defaultServicesInterval
	}
	filter := input.NewFilter(th)
	filter.Prompt = "/"
	filter.CharLimit = 64
	filter.Width = 30

	tbl := table.New(
		table.WithColumns(unitColumnsFor(80)),
		table.WithFocused(true),
		table.WithKeyMap(navKeyMap()),
		table.WithStyles(tableStyles(th)),
	)

	keys := defaultServicesKeys()
	_ = keys.apply(overrides)

	return &services{
		lister:  lister,
		manager: manager,
		theme:   th,
		audit:   actions.Record,
		table:   tbl,
		filter:  filter,
		keys:    keys,
		copier:  DefaultCopier,
		// The attention ladder is the natural first sort of a unit
		// monitor: failures first (ARCHITECTURE.md §3).
		sortKey:   unitSortActive,
		lastWidth: -1,
		interval:  interval,
	}
}

// setAudit replaces the audit sink; All uses it to install the demo no-op.
func (s *services) setAudit(audit AuditRecorder) {
	if audit != nil {
		s.audit = audit
	}
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (s *services) setCopier(copier Copier) {
	if copier != nil {
		s.copier = copier
	}
}

// setPreflight installs the optional advisory authorization check; All
// derives it from the manager when it implements actions.UnitPreflighter.
func (s *services) setPreflight(preflight func(UnitAction, string) *actions.PreflightWarning) {
	s.preflight = preflight
}

// recordAudit writes one modal decision, falling back to the live sink when
// a zero-value screen has no injected recorder.
func (s *services) recordAudit(action, target, result, detail string) error {
	if s.audit == nil {
		return actions.Record(action, target, result, detail)
	}
	return s.audit(action, target, result, detail)
}

// unitColumnsFor lays out the units table for a given width; the
// DESCRIPTION column absorbs whatever is left.
func unitColumnsFor(width int) []table.Column {
	// 28 unit + 10 active + 10 sub + 10 enabled are fixed, plus one
	// gutter cell per column.
	desc := width - 58 - 5
	if desc < 8 {
		desc = 8
	}
	return []table.Column{
		{Title: "UNIT", Width: 28},
		{Title: "ACTIVE", Width: 10},
		{Title: "SUB", Width: 10},
		{Title: "ENABLED", Width: 10},
		{Title: "DESCRIPTION", Width: desc},
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
func (s *services) SetTheme(th theme.Theme) {
	s.theme = th
	s.table.SetStyles(tableStyles(th))
}

// Init collects the first round immediately and starts the screen's
// own cadence at the configured interval.
func (s *services) Init() tea.Cmd {
	return tea.Batch(s.collect(), s.tick())
}

// tick schedules the next self-armed services tick on the screen's
// configured cadence. The chain dies naturally while the screen is
// inactive — the router delivers servicesTickMsg to the ACTIVE screen
// only, so nobody re-arms it — and Init restarts it on re-entry. That
// is the §5 cancellable-on-switch story for now: leaving and
// re-entering the screen collects immediately, and the next pending
// tick is the manual refresh.
func (s *services) tick() tea.Cmd {
	return tea.Tick(s.interval, func(time.Time) tea.Msg {
		return servicesTickMsg{}
	})
}

// Update stores collection rounds, re-arms the cadence and reports
// lifecycle outcomes. The shell's global RefreshMsg (the 2 s cadence of
// the dashboard and processes screens) is deliberately ignored: Services
// refreshes on its own 5 s cadence (ARCHITECTURE.md §3).
func (s *services) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case servicesTickMsg:
		return s, tea.Batch(s.collect(), s.tick())
	case unitsDataMsg:
		if msg.err != nil {
			s.collectErr = msg.err
		} else {
			s.collectErr = nil
			s.units = msg.services
			s.loaded = true
			s.lastGood = time.Now()
		}
		s.reapply()
	case UnitActionResultMsg:
		switch {
		case msg.Cancelled:
			s.status = "canceled"
		case msg.Err != nil:
			if needsPrivileges(msg.Err) {
				s.status = fmt.Sprintf("%s unit %s failed: needs privileges — allow via a polkit rule or an active local session", msg.Action, msg.Unit)
			} else {
				s.status = fmt.Sprintf("%s unit %s failed: %v", msg.Action, msg.Unit, msg.Err)
			}
		default:
			s.status = fmt.Sprintf("%s %s", msg.Action.past(), msg.Unit)
		}
	case copyClearMsg:
		s.copy.clear(msg)
	}
	return s, nil
}

// needsPrivileges reports whether err is an authorization refusal
// rather than a plain failure. Unit mutations ride the system bus and
// polkit decides them; an SSH session is not an active local one, so
// org.freedesktop.systemd1.manage-units demands interactive
// authentication that serverctl deliberately cannot provide — there is
// no polkit authentication agent and no password handling by design
// (ARCHITECTURE.md §7). The raw D-Bus error dump is not actionable, so
// Update replaces it with a hint when this returns true.
func needsPrivileges(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	// "policykit" also matches the org.freedesktop.PolicyKit1 service
	// name that surfaces when the polkit daemon itself is unreachable.
	return strings.Contains(msg, "interactive authentication") ||
		strings.Contains(msg, "access denied") ||
		strings.Contains(msg, "polkit") ||
		strings.Contains(msg, "policykit")
}

// collect gathers the unit listing asynchronously; the round rides back
// as a unitsDataMsg.
func (s *services) collect() tea.Cmd {
	return func() tea.Msg {
		msg := unitsDataMsg{}
		msg.services, msg.err = s.lister.Units()
		return msg
	}
}

// UpdateKey applies the screen's keymap, which shadows the global one
// (ARCHITECTURE.md §6). Modal and filter modes are exclusive: while open
// they consume every key.
func (s *services) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	if s.modalOpen {
		s.modal.UpdateKey(msg)
		return s, s.resolveModal(), true
	}
	if s.filtering {
		switch msg.String() {
		case "esc", "enter":
			s.filtering = false
			s.filter.Blur()
			return s, nil, true
		}
		var cmd tea.Cmd
		s.filter, cmd = s.filter.Update(msg)
		s.reapply()
		return s, cmd, true
	}

	switch {
	case key.Matches(msg, s.keys.Enter):
		return s, s.openDetail(), true
	case key.Matches(msg, s.keys.Copy):
		return s, s.copySelected(), true
	case key.Matches(msg, s.keys.Filter):
		s.filtering = true
		s.filter.Focus()
		return s, nil, true
	case key.Matches(msg, s.keys.Start):
		return s, s.startUnit(), true
	case key.Matches(msg, s.keys.Stop):
		return s, s.requestLifecycle(unitStop), true
	case key.Matches(msg, s.keys.Restart):
		return s, s.requestLifecycle(unitRestart), true
	case key.Matches(msg, s.keys.SortName):
		s.applySort(unitSortName)
	case key.Matches(msg, s.keys.SortActive):
		s.applySort(unitSortActive)
	default:
		// Only the navigation keys the table actually consumes are
		// claimed; every other key falls through to the global keymap
		// (q quits, ? helps, tab cycles — ARCHITECTURE.md §6 shadowing
		// is per-key, not wholesale).
		km := s.table.KeyMap
		if !key.Matches(msg, km.LineUp, km.LineDown, km.PageUp, km.PageDown,
			km.HalfPageUp, km.HalfPageDown, km.GotoTop, km.GotoBottom) {
			return s, nil, false
		}
		var cmd tea.Cmd
		s.table, cmd = s.table.Update(msg)
		return s, cmd, true
	}
	return s, nil, true
}

// UpdateMouse routes presses to the open confirmation modal, then handles
// the wheel and left clicks on the table. The wheel moves the selection by
// tableWheelStep rows, clamped at both ends, exactly the navigation the
// up/down keys offer; a left press selects the clicked table row. Click
// outside the table and events over the sidebar or header fall through to
// the shell. An open modal swallows every event.
func (s *services) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	if s.modalOpen {
		s.modal.UpdateMouse(msg)
		return s, s.resolveModal(), true
	}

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
		// The table owns the header plus its viewport rows; the filter
		// and status lines below it (and the shell footer past the
		// pane) keep their own rows, so a wheel there falls through.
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
	row, ok := tableRowAt(s.table, unitColumnsFor(s.lastWidth), event.X, event.Y)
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
func (s *services) scrollRows(delta int) {
	if len(s.view) == 0 {
		return
	}
	if delta > 0 {
		s.table.MoveDown(delta)
	} else {
		s.table.MoveUp(-delta)
	}
}

// copySelected writes the cursor's row to the injected clipboard as one
// tab-separated line of full values and arms the transient note. An empty
// listing is a no-op.
func (s *services) copySelected() tea.Cmd {
	idx, ok := selectedIndex(s.table.Cursor(), len(s.view))
	if !ok {
		return nil
	}
	if s.copier != nil {
		s.copier(serviceCopyText(s.view[idx]))
	}
	return s.copy.arm()
}

// serviceCopyText renders one unit row as plain text in the table's column
// order, keeping descriptions whole instead of clipped to the pane width.
func serviceCopyText(unit core.Service) string {
	return strings.Join([]string{
		unit.Name, unit.Active, unit.Sub, unit.FileState, unit.Description,
	}, "\t")
}

// openDetail emits the static detail for the cursor's unit.
func (s *services) openDetail() tea.Cmd {
	if len(s.view) == 0 {
		s.status = "no unit selected"
		return nil
	}
	row := s.view[s.table.Cursor()]
	fields := [][2]string{
		{"Unit", row.Name},
		{"Description", row.Description},
		{"Load", row.Load},
		{"Active", row.Active},
		{"Sub", row.Sub},
		{"File state", row.FileState},
	}
	title := "Unit " + row.Name
	lines := renderDetailFields(fields)
	return func() tea.Msg {
		return OpenDetailMsg{Title: title, Lines: lines}
	}
}

// UnitTarget implements UnitTargeter: it reports the cursor's unit so the
// shell can offer palette lifecycle actions for the selected row.
func (s *services) UnitTarget() (UnitTarget, bool) {
	if len(s.view) == 0 {
		return UnitTarget{}, false
	}
	return UnitTarget{Name: s.view[s.table.Cursor()].Name}, true
}

// startUnit starts the cursor's unit directly: starting a service is
// not destructive, so §7's confirmation gate does not apply to it. The
// one exception is the advisory polkit preflight: when the action would
// fail without an authentication agent, the warning modal appears before
// dispatch and the user can copy the equivalent command or try anyway.
// The manager call runs as a tea.Cmd; m4a's Actor audits the executed or
// failed attempt itself.
func (s *services) startUnit() tea.Cmd {
	if len(s.view) == 0 {
		s.status = "no unit selected"
		return nil
	}
	name := s.view[s.table.Cursor()].Name
	if warning := s.preflightWarning(unitStart, name); warning != nil {
		s.openUnitModal(unitStart, name, warning)
		return nil
	}
	return s.runUnit(unitStart, name)
}

// requestLifecycle opens the §7 confirmation modal for verb on the
// selected unit: stop and restart can take a machine down, so they only
// run behind an explicit answer. The same modal carries the advisory
// polkit preflight when the action would need an authentication agent.
func (s *services) requestLifecycle(verb UnitAction) tea.Cmd {
	if len(s.view) == 0 {
		s.status = "no unit selected"
		return nil
	}
	name := s.view[s.table.Cursor()].Name
	s.openUnitModal(verb, name, s.preflightWarning(verb, name))
	return nil
}

// openUnitModal arms the confirmation modal for verb on name, adding the
// advisory preflight detail when warning is non-nil.
func (s *services) openUnitModal(verb UnitAction, name string, warning *actions.PreflightWarning) {
	s.modal.Reset(verb.Question(name))
	if warning != nil {
		ApplyPreflightWarning(&s.modal, warning, s.copier)
	}
	s.modalOpen = true
	s.modalVerb = verb
	s.modalUnit = name
	s.status = ""
}

// preflightWarning asks the optional preflight port; nil disables it.
func (s *services) preflightWarning(verb UnitAction, name string) *actions.PreflightWarning {
	if s.preflight == nil {
		return nil
	}
	return s.preflight(verb, name)
}

// resolveModal closes the modal once decided. §7 wants every attempt
// traceable, split by who can see it: the screen records the modal
// states the backend cannot (denied and confirmed), while m4a's Actor
// audits the executed/failed outcome of the dispatched call itself. A
// failed "confirmed" record is left to that Actor path — a broken sink
// resurfaces folded into the dispatched call's result error — but a
// denial dispatches nothing, so its record failure must surface here
// instead of vanishing.
func (s *services) resolveModal() tea.Cmd {
	switch s.modal.Decision() {
	case confirm.Confirmed:
		verb, name := s.modalVerb, s.modalUnit
		s.modalOpen = false
		_ = s.recordAudit(verb.Action(), name, "confirmed", "")
		return s.runUnit(verb, name)
	case confirm.Denied:
		verb, name := s.modalVerb, s.modalUnit
		s.modalOpen = false
		s.status = "canceled"
		if err := s.recordAudit(verb.Action(), name, "denied", ""); err != nil {
			s.status = fmt.Sprintf("canceled, audit log write failed: %v", err)
		}
	}
	return nil
}

// runUnit dispatches one lifecycle verb through the manager port; the
// outcome rides back as a UnitActionResultMsg for the status line.
func (s *services) runUnit(verb UnitAction, name string) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch verb {
		case unitStop:
			err = s.manager.Stop(name)
		case unitRestart:
			err = s.manager.Restart(name)
		default:
			err = s.manager.Start(name)
		}
		return UnitActionResultMsg{Action: verb, Unit: name, Err: err}
	}
}

// applySort switches the sort column, flipping the direction when the
// same key repeats. A sort is a new question about the listing, so the
// cursor returns to the first row of the new order: sorting by name lands
// on the first name instead of staying on a unit carried over from the
// previous order.
func (s *services) applySort(k unitSortKey) {
	if s.sortKey == k {
		s.desc = !s.desc
	} else {
		s.sortKey = k
		s.desc = false // attention and alphabetical both read best ascending
	}
	s.reapply()
	if len(s.view) > 0 {
		// SetCursor(0) recomputes the widget's window around the new
		// first row and anchorTableCursor normalizes its private offset,
		// so a cursor that sat deep in the previous order cannot leave
		// the new first row scrolled out of view.
		s.table.SetCursor(0)
		anchorTableCursor(&s.table)
	}
}

// reapply re-derives the displayed rows from the current listing,
// filter and sort, keeping the cursor on the same unit when possible.
func (s *services) reapply() {
	name := ""
	if len(s.view) > 0 {
		name = s.view[s.table.Cursor()].Name
	}

	s.view = s.filterAndSort()
	s.table.SetRows(unitRowsFor(s.view, s.lastWidth))
	if idx := indexOfUnit(s.view, name); idx >= 0 {
		s.table.SetCursor(idx)
	} else {
		s.table.SetCursor(0)
	}
	anchorTableCursor(&s.table)
}

// filterAndSort narrows the collected listing to .service units whose
// name, description or enablement state (FileState — "disabled" finds
// the on-disk-only units too) matches the filter query, then sorts the
// survivors by the active column.
func (s *services) filterAndSort() []core.Service {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.Service, 0, len(s.units))
	for _, unit := range s.units {
		if !strings.HasSuffix(unit.Name, ".service") {
			continue
		}
		if query != "" &&
			!strings.Contains(strings.ToLower(unit.Name), query) &&
			!strings.Contains(strings.ToLower(unit.Description), query) &&
			!strings.Contains(strings.ToLower(unit.FileState), query) {
			continue
		}
		out = append(out, unit)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := func() bool {
			switch s.sortKey {
			case unitSortName:
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			default: // unitSortActive: the attention ladder first,
				// unit names as the alphabetical tie-break per rung.
				if ra, rb := attentionRank(a.Active), attentionRank(b.Active); ra != rb {
					return ra < rb
				}
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
		}()
		if s.desc {
			return !less && !equalUnitRank(a, b, s.sortKey)
		}
		return less
	})
	return out
}

// attentionRank maps a systemd active state to its rank under the
// active-state sort. The comparator is an attention bias: failed units
// come first — they are the ones needing eyes — then units still
// activating (a change in flight), then the healthy active ones, and
// finally every other state (inactive, deactivating, reloading, ...)
// in plain alphabetical order. Ascending puts failures at the top of
// the table; the desc flip inverts the whole ladder, names included.
func attentionRank(active string) int {
	switch strings.ToLower(active) {
	case "failed":
		return 0
	case "activating":
		return 1
	case "active":
		return 2
	default:
		return 3
	}
}

// equalUnitRank reports whether two units tie on the active sort column;
// stable order keeps the listing order for ties.
func equalUnitRank(a, b core.Service, k unitSortKey) bool {
	switch k {
	case unitSortActive:
		return attentionRank(a.Active) == attentionRank(b.Active) &&
			strings.EqualFold(a.Name, b.Name)
	default:
		return strings.EqualFold(a.Name, b.Name)
	}
}

func indexOfUnit(units []core.Service, name string) int {
	for i, unit := range units {
		if unit.Name == name {
			return i
		}
	}
	return -1
}

// unitRowsFor renders the displayed units as table rows clipped to
// their column widths so alignment never breaks on long descriptions.
func unitRowsFor(units []core.Service, width int) []table.Row {
	cols := unitColumnsFor(width)
	rows := make([]table.Row, 0, len(units))
	for _, unit := range units {
		rows = append(rows, table.Row{
			clip(unit.Name, cols[0].Width),
			clip(unit.Active, cols[1].Width),
			clip(unit.Sub, cols[2].Width),
			clip(unit.FileState, cols[3].Width),
			clip(unit.Description, cols[4].Width),
		})
	}
	return rows
}

// emptyMessage names why the table is empty: no round listed any unit,
// or the active filter kept none.
func (s *services) emptyMessage() string {
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		return fmt.Sprintf("no services match %q", q)
	}
	return "no services collected"
}

// unitStateCounts tallies the displayed units by attention rank so the
// status line can summarize the listing health in the theme's state
// tones.
type unitStateCounts struct {
	failed, activating, active int
}

// countUnitStates classifies the displayed units by the same ladder the
// active sort uses: failures, then units still changing, then the healthy
// ones.
func countUnitStates(units []core.Service) unitStateCounts {
	var counts unitStateCounts
	for _, unit := range units {
		switch attentionRank(unit.Active) {
		case 0:
			counts.failed++
		case 1:
			counts.activating++
		case 2:
			counts.active++
		}
	}
	return counts
}

// Title implements Screen.
func (s *services) Title() string { return "Services" }

// Hints implements Screen: the services keymap as the help overlay
// shows it below the global section.
func (s *services) Hints() []key.Binding {
	return s.keys.hints()
}

// View renders the table with a filter line and a status line, or the
// confirmation modal when one is open.
func (s *services) View(width, height int) string {
	if s.modalOpen {
		return s.modal.View(width, height)
	}

	if width != s.lastWidth {
		s.lastWidth = width
		s.table.SetColumns(unitColumnsFor(width))
		s.table.SetWidth(width)
		// Column widths changed: the rows must be reclipped.
		s.table.SetRows(unitRowsFor(s.view, width))
	}

	body := height - 1 // status line
	if s.filtering {
		body--
	}
	if body > 0 && s.table.Height() != body-1 {
		s.table.SetHeight(body)
		anchorTableCursor(&s.table)
	}

	muted := lipgloss.NewStyle().Foreground(s.theme.Muted)
	danger := lipgloss.NewStyle().Foreground(s.theme.Danger)

	tableView := s.table.View()
	if s.loaded && len(s.view) == 0 && body > 1 {
		tableView = emptyTableView(tableView, body, s.emptyMessage(), width, muted)
	}

	lines := []string{tableView}
	if s.filtering {
		lines = append(lines, s.filter.View())
	}
	lines = append(lines, s.statusLine(muted, danger))

	// The table renders its own rows; the status line is plain, so the
	// composed height matches body+2 by construction.
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// statusLine composes the one-line footer: the collection error first
// — with the muted age of the listing still on screen while it stays
// (§5's keeps-last-good state) — the muted collecting state until the
// first round lands, else the listing health summary plus the last
// action outcome. The health counts, the active sort and an active
// filter carry the theme's state tones so the parts needing eyes read at
// a glance amid the muted context.
func (s *services) statusLine(muted, danger lipgloss.Style) string {
	if s.collectErr != nil {
		return appendCopyNote(errStatus(s.collectErr, s.lastGood, muted, danger), s.copy.status, muted)
	}
	if !s.loaded {
		return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
	}
	sortTone := lipgloss.NewStyle().Foreground(s.theme.Secondary)
	filterTone := lipgloss.NewStyle().Foreground(s.theme.Accent)
	successTone := lipgloss.NewStyle().Foreground(s.theme.Success)
	warningTone := lipgloss.NewStyle().Foreground(s.theme.Warning)

	counts := countUnitStates(s.view)
	parts := []string{muted.Render(fmt.Sprintf("%d services", len(s.view)))}
	// Failures first: they are the reason to look at this screen. The
	// zero buckets stay silent so a healthy listing reads short.
	if counts.failed > 0 {
		parts = append(parts, danger.Render(fmt.Sprintf("%d failed", counts.failed)))
	}
	if counts.activating > 0 {
		parts = append(parts, warningTone.Render(fmt.Sprintf("%d activating", counts.activating)))
	}
	if counts.active > 0 {
		parts = append(parts, successTone.Render(fmt.Sprintf("%d active", counts.active)))
	}
	parts = append(parts, sortTone.Render(fmt.Sprintf("sort %s %s", s.sortKey, sortArrow(s.desc))))
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		parts = append(parts, filterTone.Render(fmt.Sprintf("filter %q", q)))
	}
	if s.status != "" {
		parts = append(parts, muted.Render(s.status))
	}
	return appendCopyNote(strings.Join(parts, " · "), s.copy.status, muted)
}

// FocusAttention lands the Services screen on the failed units behind a
// dashboard attention row (ARCHITECTURE.md §3/§6): the attention sort
// comes back, the filter clears, and the first failed unit is selected,
// so the jump never lands on a filtered or name-sorted listing.
func (s *services) FocusAttention(kind AttentionKind) {
	if kind != AttentionFailedUnits {
		return
	}
	s.filtering = false
	s.filter.Blur()
	s.filter.SetValue("")
	s.sortKey = unitSortActive
	s.desc = false
	s.reapply()
	for i, unit := range s.view {
		if strings.EqualFold(unit.Active, "failed") {
			s.table.SetCursor(i)
			anchorTableCursor(&s.table)
			return
		}
	}
}

var _ AttentionFocuser = (*services)(nil)
