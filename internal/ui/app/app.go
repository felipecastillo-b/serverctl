// Package app wires the root Bubble Tea model of serverctl: it hosts the
// sidebar, the active screen, the refresh ticker, the global keymap, mouse
// input, the help overlay and the command palette.
package app

import (
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/config"
	"github.com/felipecastillo-b/serverctl/internal/demo"
	"github.com/felipecastillo-b/serverctl/internal/ui/confirm"
	"github.com/felipecastillo-b/serverctl/internal/ui/help"
	"github.com/felipecastillo-b/serverctl/internal/ui/keys"
	"github.com/felipecastillo-b/serverctl/internal/ui/palette"
	"github.com/felipecastillo-b/serverctl/internal/ui/screens"
	"github.com/felipecastillo-b/serverctl/internal/ui/sidebar"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// tick produces the shared screens.RefreshMsg every configured interval;
// the active screen re-collects its data on it (wired since M2).

const (
	// minWidth and minHeight bound the smallest terminal the shell lays
	// out; below them a placeholder is rendered instead of a broken TUI.
	minWidth  = 40
	minHeight = 8
)

// Model is the root tea.Model of the UI shell.
type Model struct {
	cfg      config.Config
	theme    theme.Theme
	keys     keys.Global
	sidebar  sidebar.Model
	screens  []screens.Screen
	active   screens.ID
	showHelp bool
	// stack holds pushed screens; the top is the last element. Empty
	// means the active module owns the pane.
	stack []screens.Screen
	// palette is the command palette overlay; a field (not a pointer)
	// because Model runs on value receivers and tests mutate fields
	// directly.
	palette palette.Model
	// paletteActions is the context-action list offered by the palette;
	// the index in Model.paletteActions matches the item appended after
	// the module titles.
	paletteActions []paletteAction
	// confirm is the root-owned confirmation gating palette actions, and
	// confirmOpen is its exclusivity gate, like a screen's modalOpen: while
	// it is set every key and mouse event reaches the modal and is
	// swallowed.
	confirm     confirm.Model
	confirmOpen bool
	// pendingAction is the palette action awaiting the root confirmation.
	pendingAction paletteAction
	// signal dispatches a confirmed process signal; production points it
	// at actions.Actor, tests inject fakes.
	signal func(pid int, sig actions.ProcessSignal) error
	// unitAction dispatches a unit lifecycle verb; production points it
	// at actions.Actor, tests inject fakes.
	unitAction func(action screens.UnitAction, unit string) error
	// unitPreflight is the optional advisory polkit preflight for palette
	// lifecycle actions. Nil disables it; production derives it from the
	// unit manager.
	unitPreflight func(action screens.UnitAction, unit string) *actions.PreflightWarning
	width         int
	height        int
	now           time.Time
	// identity is the "user@host" label rendered at the right of the
	// header; empty when neither component is available.
	identity string
	// audit records the root confirmation decisions. Production points
	// it at actions.Record; demo mode injects a no-op so simulated
	// actions never create an audit log.
	audit screens.AuditRecorder
	// copier writes pushed detail screens to the clipboard; production
	// uses OSC52, tests inject a recorder.
	copier screens.Copier
	// demo marks the shell as the deterministic --demo mode. It only
	// affects the header marker; data isolation lives in the sources.
	demo bool
}

// paletteActionKind distinguishes the context-action families the palette
// lists after the module titles.
type paletteActionKind int

const (
	paletteProcessSignal paletteActionKind = iota
	paletteUnitLifecycle
	paletteTheme
)

// paletteAction is one context action offered by the palette. The index in
// Model.paletteActions matches the item appended after the module titles.
type paletteAction struct {
	kind paletteActionKind
	// process signal
	pid  int
	name string
	sig  actions.ProcessSignal
	// unit lifecycle
	action screens.UnitAction
	unit   string
	// theme preset
	themeName string
	confirm   bool
}

// Options carries the injectable wiring of the root model: the source
// bundle, the header identity and the audit sink. Production builds them
// from the live system; tests and --demo inject fixtures. Mono selects the
// runtime no-color palette and its reverse-video selection cues.
type Options struct {
	Sources  screens.Sources
	Identity string
	Audit    screens.AuditRecorder
	Demo     bool
	Mono     bool
	// UnitPreflight overrides the advisory polkit preflight for unit
	// lifecycle actions. Nil derives it from Sources.Units when that
	// manager implements actions.UnitPreflighter.
	UnitPreflight func(action screens.UnitAction, unit string) *actions.PreflightWarning
}

// LiveOptions returns the production wiring against the live system. Mono
// is set by the entrypoint when NO_COLOR is active.
func LiveOptions(mono bool) Options {
	sys := collectors.New("/")
	return Options{
		Sources:  screens.SourcesFromSystem(sys),
		Identity: headerIdentity(sys),
		Mono:     mono,
	}
}

// DemoOptions returns the deterministic demo wiring: fixed data, a fixed
// identity and simulated actions with no system or audit access.
func DemoOptions(mono bool) Options {
	return Options{
		Sources:  demo.Sources(),
		Identity: demo.Identity,
		Audit:    demo.NoopAudit,
		Demo:     true,
		Mono:     mono,
	}
}

// New builds the root model against the live kernel interfaces.
func New(cfg config.Config) Model {
	return NewWithOptions(cfg, LiveOptions(false))
}

// NewWithSystem builds the root model reading system data from sys. Tests
// point it at collector fixtures; production always uses New.
func NewWithSystem(cfg config.Config, sys collectors.System) Model {
	return NewWithOptions(cfg, Options{
		Sources:  screens.SourcesFromSystem(sys),
		Identity: headerIdentity(sys),
		// NewWithSystem is the fixture-backed constructor: never let a
		// host's live polkit state leak into a test or a fixture.
		UnitPreflight: func(screens.UnitAction, string) *actions.PreflightWarning { return nil },
	})
}

// NewDemo builds the root model over the deterministic demo sources: fixed
// data, a fixed identity and simulated actions with no system or audit
// access.
func NewDemo(cfg config.Config) Model {
	return NewWithOptions(cfg, DemoOptions(false))
}

// NewWithOptions builds the root model from the injected wiring. Nil
// adapters fall back to the live action layer, the real audit log and the
// wall clock, so New and NewWithSystem keep their old behavior.
func NewWithOptions(cfg config.Config, opts Options) Model {
	global := keys.DefaultGlobal()
	_ = global.ApplyOverrides(cfg.Keys)

	src := opts.Sources
	if src.Signal == nil {
		src.Signal = actions.Actor{}
	}
	if src.Units == nil {
		src.Units = actions.Actor{}
	}
	audit := opts.Audit
	if audit == nil {
		audit = src.Audit
	}
	if audit == nil {
		audit = actions.Record
	}
	src.Audit = audit
	if src.Copy == nil {
		// The live shell resolves the opt-in clipboard fallback here;
		// demo and tests inject their own copier and never reach it.
		src.Copy = screens.NewCopier(cfg.ClipboardFallback)
	}
	if src.Now == nil {
		src.Now = time.Now
	}

	th := theme.FromName(cfg.Theme)
	if opts.Mono {
		th = theme.Mono()
	}
	list := screens.All(th, src, cadences(cfg), cfg.ScreenKeys, navKeys(global))
	titles := make([]string, len(list))
	for i, s := range list {
		titles[i] = s.Title()
	}

	signal := src.Signal
	units := src.Units
	unitPreflight := opts.UnitPreflight
	if unitPreflight == nil {
		unitPreflight = screens.UnitPreflight(units)
	}

	return Model{
		cfg:     cfg,
		theme:   th,
		keys:    global,
		sidebar: sidebar.New(screens.IDs(), titles),
		screens: list,
		palette: palette.New(titles, th),
		confirm: confirm.New("", th),
		signal:  signal.Signal,
		unitAction: func(action screens.UnitAction, unit string) error {
			switch action {
			case screens.UnitStop:
				return units.Stop(unit)
			case screens.UnitRestart:
				return units.Restart(unit)
			default:
				return units.Start(unit)
			}
		},
		unitPreflight: unitPreflight,
		active:        screens.Dashboard,
		now:           time.Now(),

		identity: opts.Identity,
		audit:    audit,
		copier:   src.Copy,
		demo:     opts.Demo,
	}
}

// cadences resolves the configured per-chain intervals into the
// screens package's duration shape: config owns the YAML keys and
// seconds, screens own the durations, and this is the only place the
// two meet. Config.Load fills every key (defaults merged per key), so
// every chain resolves; a hand-built Config with no intervals reads
// zero, which the screen constructors replace with the built-in
// defaults.
func cadences(cfg config.Config) screens.Cadences {
	return screens.Cadences{
		Services:          cfg.Cadence(config.IntervalServices),
		Logs:              cfg.Cadence(config.IntervalLogs),
		Storage:           cfg.Cadence(config.IntervalStorage),
		Attention:         cfg.Cadence(config.IntervalAttention),
		NetworkInterfaces: cfg.Cadence(config.IntervalNetworkInterfaces),
		NetworkSockets:    cfg.Cadence(config.IntervalNetworkSockets),
		Packages:          cfg.Cadence(config.IntervalPackages),
		UsersSessions:     cfg.Cadence(config.IntervalUsersSessions),
		UsersAttempts:     cfg.Cadence(config.IntervalUsersAttempts),
		Containers:        cfg.Cadence(config.IntervalContainers),
	}
}

// navKeys forwards the resolved global navigation bindings to the
// dashboard's attention panel, so user overrides in `keys` keep working
// there (ARCHITECTURE.md §6).
func navKeys(global keys.Global) screens.NavKeys {
	return screens.NavKeys{Up: global.Up, Down: global.Down, Select: global.Select}
}

// Init starts the refresh ticker AND the active screen's initial data
// collection; without the latter the dashboard would render its
// "collecting..." state idle until the first tick.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.tick(), m.screens[m.active].Init())
}

// tick schedules the next refresh tick after the configured interval.
func (m Model) tick() tea.Cmd {
	return tea.Tick(time.Duration(m.cfg.RefreshSeconds)*time.Second,
		func(t time.Time) tea.Msg { return screens.RefreshMsg(t) })
}

// Update routes incoming messages to the shell and the active screen.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case screens.RefreshMsg:
		m.now = time.Time(msg)
		// Forward the refresh tick to the top screen; stub screens ignore
		// it, live screens re-collect their data on it.
		updated, cmd := m.topScreen().Update(msg)
		m.setTop(updated)
		return m, tea.Batch(cmd, m.tick())
	case screens.OpenDetailMsg:
		// A screen pushes a static detail; the app owns the stack, so
		// the pushed screen's Init is the only command to return. The
		// detail inherits the shell's copier so tests and demo never
		// touch the real clipboard.
		m.stack = append(m.stack, screens.NewDetailWithCopier(msg.Title, msg.Lines, m.copier))
		return m, m.topScreen().Init()
	case screens.JumpMsg:
		// The dashboard's attention rows ask the shell to activate the
		// owning module and focus the data behind the category. The
		// shell owns the stack and the screen registry, so the jump is
		// resolved here, not by the emitting screen.
		return m.jumpTo(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.MouseMsg:
		return m.handleMouse(msg)
	default:
		// Every other message (screen data results, action outcomes, ...)
		// belongs to the top screen. Swallowing them here once left the
		// dashboard stuck on "collecting..."; the router MUST forward.
		updated, cmd := m.topScreen().Update(msg)
		m.setTop(updated)
		return m, cmd
	}
}

// topScreen returns the screen that currently owns input and the content
// pane: the last pushed screen when the stack is non-empty, otherwise the
// active module.
func (m Model) topScreen() screens.Screen {
	if n := len(m.stack); n > 0 {
		return m.stack[n-1]
	}
	return m.screens[m.active]
}

// setTop writes updated back to wherever topScreen came from.
func (m Model) setTop(updated screens.Screen) {
	if n := len(m.stack); n > 0 {
		m.stack[n-1] = updated
		return
	}
	m.screens[m.active] = updated
}

// handleKey applies the input rules of ARCHITECTURE.md §6. While the
// help overlay or the command palette is open, it is modal: only the
// overlay's keys act and everything else is swallowed. Otherwise the top
// screen's keymap shadows the global one per key: sort, filter and signal
// bindings are claimed before any global action can fire.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.showHelp {
		if key.Matches(msg, m.keys.Help, m.keys.Back) {
			m.showHelp = false
		}
		return m, nil
	}
	if m.palette.Open() {
		return m.handlePaletteKey(msg)
	}
	if m.confirmOpen {
		m.confirm.UpdateKey(msg)
		return m.resolveRootConfirm()
	}

	updated, cmd, handled := m.topScreen().UpdateKey(msg)
	if handled {
		m.setTop(updated)
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Palette):
		m.openPalette()
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
	case key.Matches(msg, m.keys.NextScreen):
		updated, cmd := m.setActive(m.cycle(1))
		return updated, cmd
	case key.Matches(msg, m.keys.PrevScreen):
		updated, cmd := m.setActive(m.cycle(-1))
		return updated, cmd
	case key.Matches(msg, m.keys.Up):
		m.sidebar.MoveUp()
	case key.Matches(msg, m.keys.Down):
		m.sidebar.MoveDown()
	case key.Matches(msg, m.keys.Select):
		updated, cmd := m.setActive(m.sidebar.Selected())
		return updated, cmd
	case key.Matches(msg, m.keys.Back):
		// esc pops one pushed screen. Emptying the stack hands the pane
		// back to the module, which is re-initialized so its data is
		// fresh; at the top level with no pushed screens this stays a
		// no-op.
		if len(m.stack) > 0 {
			m.stack = m.stack[:len(m.stack)-1]
			if len(m.stack) == 0 {
				return m, m.screens[m.active].Init()
			}
			return m, nil
		}
	}
	return m, nil
}

// handlePaletteKey routes a keypress through the open palette, the same
// modal-first claiming the help overlay applies: the palette key
// toggles it closed, esc closes it, enter selects the highlighted item,
// and every other key is claimed by the palette itself (filter text or
// swallowed). The first len(screens) items jump to their module via
// setActive; items past that are context actions gated by the root
// confirmation. Data messages keep flowing to the active screen
// underneath; the palette only claims keys and the render.
func (m Model) handlePaletteKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Palette) {
		m.palette.Hide()
		return m, nil
	}

	action, cmd := m.palette.UpdateKey(msg)
	switch action {
	case palette.ActionClose:
		m.palette.Hide()
	case palette.ActionSelect:
		index, ok := m.palette.SelectedIndex()
		if !ok {
			return m, cmd
		}
		m.palette.Hide()
		if index < len(m.screens) {
			updated, jumpCmd := m.setActive(screens.IDs()[index])
			return updated, jumpCmd
		}
		actionIndex := index - len(m.screens)
		if actionIndex < 0 || actionIndex >= len(m.paletteActions) {
			return m, cmd
		}
		pending := m.paletteActions[actionIndex]
		if pending.kind == paletteTheme {
			return m.setTheme(pending.themeName), nil
		}
		if pending.kind == paletteUnitLifecycle {
			if warning := m.unitPreflightWarning(pending.action, pending.unit); warning != nil {
				m.pendingAction = pending
				m.confirm.Reset(m.paletteQuestion(pending))
				screens.ApplyPreflightWarning(&m.confirm, warning, m.copier)
				m.confirmOpen = true
				return m, cmd
			}
		}
		if !pending.confirm {
			return m, m.dispatchPaletteAction(pending)
		}
		m.pendingAction = pending
		m.confirm.Reset(m.paletteQuestion(pending))
		m.confirmOpen = true
	}
	return m, cmd
}

// openPalette rebuilds the palette items and opens it. The module titles
// always come first so their indices match screens; when the top screen
// reports a selected process, the TERM, KILL and HUP context actions follow,
// and when it reports a selected unit, the Start/Stop/Restart lifecycle
// actions follow. The built-in theme presets close the list; their
// paletteAction entries line up with those indices.
func (m *Model) openPalette() {
	items := make([]string, 0, len(m.screens)+len(config.ThemeNames())+6)
	for _, s := range m.screens {
		items = append(items, s.Title())
	}
	m.paletteActions = nil
	if targeter, ok := m.topScreen().(screens.SignalTargeter); ok {
		if target, ok := targeter.SignalTarget(); ok {
			for _, sig := range []actions.ProcessSignal{
				actions.SignalTerm, actions.SignalKill, actions.SignalHup,
			} {
				items = append(items,
					fmt.Sprintf("Send %s to pid %d (%s)", sig, target.PID, target.Name))
				m.paletteActions = append(m.paletteActions,
					paletteAction{
						kind: paletteProcessSignal, pid: target.PID,
						name: target.Name, sig: sig, confirm: true,
					})
			}
		}
	}
	if targeter, ok := m.topScreen().(screens.UnitTargeter); ok {
		if target, ok := targeter.UnitTarget(); ok {
			for _, action := range []screens.UnitAction{
				screens.UnitStart, screens.UnitStop, screens.UnitRestart,
			} {
				items = append(items, unitActionTitle(action, target.Name))
				m.paletteActions = append(m.paletteActions, paletteAction{
					kind: paletteUnitLifecycle, action: action, unit: target.Name,
					confirm: action != screens.UnitStart,
				})
			}
		}
	}
	// Theme presets are color, so no-color mode hides them: selecting one
	// would have no visible effect.
	if !m.theme.Mono {
		for _, name := range config.ThemeNames() {
			title := "Theme: " + name
			if name == m.theme.Name {
				title += " (current)"
			}
			items = append(items, title)
			m.paletteActions = append(m.paletteActions, paletteAction{
				kind: paletteTheme, themeName: name,
			})
		}
	}
	m.palette.SetItems(items)
	m.palette.Show()
}

// setTheme applies a built-in preset to the shell and every live screen
// in place, preserving their data and selection. Pushed detail screens
// render plain text, so the stack needs no restyle. The switch is
// session-local: the config file is not written.
func (m Model) setTheme(name string) Model {
	if m.theme.Mono {
		// Color is disabled for this session; a preset would reintroduce
		// color sequences the user asked to suppress.
		return m
	}
	th := theme.FromName(name)
	m.theme = th
	m.cfg.Theme = th.Name
	for _, s := range m.screens {
		if setter, ok := s.(screens.ThemeSetter); ok {
			setter.SetTheme(th)
		}
	}
	m.palette.SetTheme(th)
	m.confirm.SetTheme(th)
	return m
}

// unitPreflightWarning asks the optional advisory preflight port; nil
// disables it.
func (m Model) unitPreflightWarning(action screens.UnitAction, unit string) *actions.PreflightWarning {
	if m.unitPreflight == nil {
		return nil
	}
	return m.unitPreflight(action, unit)
}

// unitActionTitle is the palette item wording for a unit lifecycle verb.
func unitActionTitle(action screens.UnitAction, unit string) string {
	switch action {
	case screens.UnitStop:
		return fmt.Sprintf("Stop unit %s", unit)
	case screens.UnitRestart:
		return fmt.Sprintf("Restart unit %s", unit)
	default:
		return fmt.Sprintf("Start unit %s", unit)
	}
}

// paletteQuestion is the root confirmation wording for act: process
// signals name the pid and process, lifecycle verbs use the screen's §7
// prompt.
func (m Model) paletteQuestion(act paletteAction) string {
	if act.kind == paletteUnitLifecycle {
		return act.action.Question(act.unit)
	}
	return fmt.Sprintf("Send %s to pid %d (%s)?", act.sig, act.pid, act.name)
}

// auditDecision names act in the audit vocabulary: the action namespace
// plus its target.
func auditDecision(act paletteAction) (action, target string) {
	if act.kind == paletteUnitLifecycle {
		return act.action.Action(), act.unit
	}
	return "process.signal", fmt.Sprintf("pid %d (%s)", act.pid, act.name)
}

// dispatchPaletteAction returns the command that executes act through the
// injected action layer and reports the outcome to the screen that owns
// the target.
func (m Model) dispatchPaletteAction(act paletteAction) tea.Cmd {
	if act.kind == paletteUnitLifecycle {
		unitAction := m.unitAction
		return func() tea.Msg {
			return screens.UnitActionResultMsg{
				Action: act.action, Unit: act.unit,
				Err: unitAction(act.action, act.unit)}
		}
	}
	signal := m.signal
	return func() tea.Msg {
		return screens.ProcessSignalResultMsg{
			PID: act.pid, Signal: act.sig,
			Err: signal(act.pid, act.sig)}
	}
}

// paletteResult builds the outcome message for act without dispatching:
// the audit-failure and denial paths both use it.
func paletteResult(act paletteAction, err error, cancelled bool) tea.Msg {
	if act.kind == paletteUnitLifecycle {
		return screens.UnitActionResultMsg{
			Action: act.action, Unit: act.unit, Err: err, Cancelled: cancelled}
	}
	return screens.ProcessSignalResultMsg{
		PID: act.pid, Signal: act.sig, Err: err, Cancelled: cancelled}
}

// recordAudit writes one root decision through the injected sink, falling
// back to the real audit log for a zero-value model.
func (m Model) recordAudit(action, target, result, detail string) error {
	if m.audit == nil {
		return actions.Record(action, target, result, detail)
	}
	return m.audit(action, target, result, detail)
}

// resolveRootConfirm closes the root confirmation once decided and, when
// confirmed, dispatches the pending palette action. The shell records the
// decision before any dispatch; a failed confirmed audit aborts the
// action, while the action layer audits the dispatch outcome itself.
func (m Model) resolveRootConfirm() (Model, tea.Cmd) {
	action := m.pendingAction
	switch m.confirm.Decision() {
	case confirm.Pending:
		return m, nil
	case confirm.Confirmed:
		m.confirmOpen = false
		m.pendingAction = paletteAction{}
		auditAction, target := auditDecision(action)
		err := m.recordAudit(auditAction, target, "confirmed", "")
		if err != nil {
			return m, func() tea.Msg { return paletteResult(action, err, false) }
		}
		return m, m.dispatchPaletteAction(action)
	case confirm.Denied:
		m.confirmOpen = false
		m.pendingAction = paletteAction{}
		auditAction, target := auditDecision(action)
		err := m.recordAudit(auditAction, target, "denied", "")
		return m, func() tea.Msg { return paletteResult(action, err, true) }
	}
	return m, nil
}

// handleMouse offers every press to the active screen first: a screen
// with an open confirmation modal is exclusive and swallows the event
// before the shell acts (ARCHITECTURE.md §7). Screens render inside the
// content pane, below the one-row header and to the right of the sidebar,
// so every event is translated into that pane before delivery: a screen
// hit-tests exactly the cells it rendered. Events over the sidebar or the
// header arrive with negative coordinates and screens ignore them, but an
// open modal still swallows them. Unclaimed presses fall through to the
// sidebar hit-test in raw terminal coordinates: the sidebar column starts
// below the header, so screen row y maps to sidebar row y-1. Mouse input
// stays inert while the help overlay or the palette is open; both overlays
// are keyboard-only.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.showHelp || m.palette.Open() {
		return m, nil
	}

	local := msg
	local.X -= sidebar.Width
	local.Y--
	if m.confirmOpen {
		// Model runs on value receivers, so the geometry recorded by the
		// last View render cannot survive on this copied field. Seed it
		// with the same bounds View uses before hit-testing; the render
		// is otherwise pure and its output is discarded.
		m.confirm.View(m.contentWidth(), m.height-2)
		m.confirm.UpdateMouse(local)
		return m.resolveRootConfirm()
	}

	event := tea.MouseEvent(msg)
	updated, cmd, handled := m.topScreen().UpdateMouse(local)
	if handled {
		m.setTop(updated)
		return m, cmd
	}

	// The sidebar is the shell's module switcher: a click activates the
	// entry under the pointer, and the wheel cycles modules like
	// tab/shift+tab — the same keyboard parity the rest of the shell keeps.
	if event.X < sidebar.Width && event.Y >= 1 {
		if event.Action == tea.MouseActionPress {
			switch event.Button {
			case tea.MouseButtonWheelUp:
				updated, cmd := m.setActive(m.cycle(-1))
				return updated, cmd
			case tea.MouseButtonWheelDown:
				updated, cmd := m.setActive(m.cycle(1))
				return updated, cmd
			}
		}
		if event.Action != tea.MouseActionPress || event.Button != tea.MouseButtonLeft {
			return m, nil
		}
		if id, ok := m.sidebar.SelectAtRow(event.Y - 1); ok {
			updated, cmd := m.setActive(id)
			return updated, cmd
		}
	}
	return m, nil
}

// cycle returns the screen ID delta positions away from the active one,
// wrapping around both ends of the registry.
func (m Model) cycle(delta int) screens.ID {
	n := len(m.screens)
	return screens.ID(((int(m.active)+delta)%n + n) % n)
}

// jumpTo activates the module an attention row names and asks the target
// to land on the data behind the category (ARCHITECTURE.md §3/§6). The
// focus call is best-effort: a screen without the contract still gets
// the module jump.
func (m Model) jumpTo(msg screens.JumpMsg) (tea.Model, tea.Cmd) {
	updated, cmd := m.setActive(msg.ID)
	if msg.Attention != "" {
		if focuser, ok := updated.screens[msg.ID].(screens.AttentionFocuser); ok {
			focuser.FocusAttention(msg.Attention)
		}
	}
	return updated, cmd
}

// setActive switches the active screen, moves the sidebar selection to
// match, and returns the new screen's initial command.
func (m Model) setActive(id screens.ID) (Model, tea.Cmd) {
	m.active = id
	m.sidebar.SetSelected(id)
	// A module switch abandons pushed details: the new module owns the
	// pane from the base of a fresh stack.
	m.stack = nil
	return m, m.screens[m.active].Init()
}

// View renders the shell: header bar, sidebar plus active screen (or
// an overlay: the help listing or the command palette), and the footer
// hint bar.
func (m Model) View() string {
	if m.width < minWidth || m.height < minHeight {
		return fmt.Sprintf("terminal too small: need at least %dx%d, got %dx%d",
			minWidth, minHeight, m.width, m.height)
	}

	contentHeight := m.height - 2 // One header row and one footer row.

	var body string
	switch {
	case m.showHelp:
		body = help.Overlay(m.keys.Bindings(), m.topScreen().Hints(),
			m.theme, m.width, contentHeight)
	case m.palette.Open():
		body = m.palette.View(m.width, contentHeight)
	case m.confirmOpen:
		// The root confirmation replaces the content pane only: the
		// sidebar, header and footer stay visible, and the event
		// translation above keeps matching what the modal renders.
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			m.sidebar.View(m.theme, contentHeight),
			m.confirm.View(m.contentWidth(), contentHeight),
		)
	default:
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			m.sidebar.View(m.theme, contentHeight),
			m.topScreen().View(m.contentWidth(), contentHeight),
		)
	}

	return lipgloss.JoinVertical(lipgloss.Left, m.headerView(), body, m.footerView())
}

// contentWidth is the width available to the active screen next to the
// sidebar, floored at zero.
func (m Model) contentWidth() int {
	if w := m.width - sidebar.Width; w > 0 {
		return w
	}
	return 0
}

// footerView renders the bottom bar: a compact join of the global
// keybindings as "key description" pairs. Hints are fitted whole; the
// MaxWidth stays only as a belt-and-suspenders no-op after the fitter.
func (m Model) footerView() string {
	bindings := m.keys.Bindings()
	parts := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		h := binding.Help()
		parts = append(parts, h.Key+" "+h.Desc)
	}
	return lipgloss.NewStyle().
		Foreground(m.theme.Muted).
		MaxWidth(m.width).
		Render(fitFooterHints(parts, m.width))
}

// footerSep separates footer hints. Hints are atomic to the fitter, so
// this separator only ever appears between two whole hints.
const footerSep = "  ·  "

// fitFooterHints greedily joins whole hint parts with footerSep into a
// footer line that fits width display columns. The width contract
// includes the line's leading space (the footer bar's left padding) and
// every separator: lipgloss.Width(result) <= width always holds. The
// result carries no trailing separator.
//
// Hints are kept whole because the shell truncates entire lines at the
// terminal edge: clipping a joined line cuts the last hint mid-word.
// Parts are added in order until the first one that does not fit, which
// ends the fit — later hints are dropped whole rather than skipped,
// keeping the footer's stable key order free of misleading gaps. When
// width is zero, or cannot hold the leading space plus the first hint,
// the footer renders empty.
func fitFooterHints(parts []string, width int) string {
	if width <= 0 {
		return ""
	}
	line := ""
	fitted := false
	for _, part := range parts {
		candidate := " " + part
		if fitted {
			candidate = line + footerSep + part
		}
		if lipgloss.Width(candidate) > width {
			break
		}
		line = candidate
		fitted = true
	}
	return line
}
