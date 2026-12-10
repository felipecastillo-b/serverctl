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

	"github.com/felipecastillo-b/serverctl/internal/collectors"
	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/format"
	"github.com/felipecastillo-b/serverctl/internal/ui/input"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// The Network module's two cadences of ARCHITECTURE.md §3: interfaces
// at 2 s — traffic rates only exist between two reads, so the counter
// window stays tight — and sockets at 5 s, deliberately slower — a
// port table barely churns and every round walks /proc/<pid>/fd for
// the listener PIDs. Two chains, one screen: each re-arms itself and
// dies independently while the screen is inactive. Both are the
// built-in defaults the config `intervals.network.interfaces` and
// `intervals.network.sockets` overrides replace.
const (
	defaultNetInterval   = 2 * time.Second
	defaultSocksInterval = 5 * time.Second
)

// netTickMsg re-arms one interfaces round of the 2 s chain.
type netTickMsg struct{}

// sockTickMsg re-arms one listeners+connections round of the 5 s chain.
type sockTickMsg struct{}

// netDataMsg carries one interfaces round: the listing (rates still
// zero — the screen's tracker fills them), the error that killed the
// round, and at, the instant the round started, from which the
// tracker's elapsed window is measured.
type netDataMsg struct {
	at     time.Time
	ifaces []core.NetworkInterface
	err    error
}

// sockDataMsg carries one sockets round: BOTH listings, each with its
// own error — one failed half never blanks the other (the storageDataMsg
// pattern).
type sockDataMsg struct {
	listeners   []core.ListenPort
	listenErr   error
	connections []core.Connection
	connErr     error
}

// netView is which of the three listings the table renders; `v` cycles
// them. All three ride two collection rounds, so a swap re-renders
// without re-collecting.
type netView int

const (
	netInterfaces netView = iota
	netPorts
	netConnections

	// netViewCount is how many listings the view key cycles.
	netViewCount = 3
)

func (v netView) String() string {
	switch v {
	case netPorts:
		return "ports"
	case netConnections:
		return "connections"
	default:
		return "interfaces"
	}
}

// label is the switcher spelling of a view.
func (v netView) label() string {
	switch v {
	case netPorts:
		return "Ports"
	case netConnections:
		return "Connections"
	default:
		return "Interfaces"
	}
}

// ifaceSortKey names the column the interfaces table is ordered by.
type ifaceSortKey int

const (
	ifaceSortName ifaceSortKey = iota
	ifaceSortRx
	ifaceSortTx
)

func (k ifaceSortKey) String() string {
	switch k {
	case ifaceSortRx:
		return "rx/s"
	case ifaceSortTx:
		return "tx/s"
	default:
		return "name"
	}
}

// connSortKey names the column the connections table is ordered by.
type connSortKey int

const (
	// connSortState is the default: the attention ladder — live
	// conversations first, the connections analogue of the services
	// screen's failed-units-first ranking.
	connSortState connSortKey = iota
	connSortLocal
)

func (k connSortKey) String() string {
	switch k {
	case connSortLocal:
		return "local"
	default:
		return "state"
	}
}

// networkKeys holds the configurable actions of the Network screen.
type networkKeys struct {
	CycleView, Filter, SortName, SortRx, SortTx, SortPort, SortState, SortLocal, Copy key.Binding
}

// defaultNetworkKeys returns the built-in network bindings.
func defaultNetworkKeys() networkKeys {
	return networkKeys{
		CycleView: key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "interfaces/ports/connections view")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		SortName:  key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "sort by name (interfaces)")),
		SortRx:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "sort by rx/s (interfaces)")),
		SortTx:    key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "sort by tx/s (interfaces)")),
		SortPort:  key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "sort by port (ports)")),
		SortState: key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort by state (connections)")),
		SortLocal: key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "sort by local (connections)")),
		Copy:      key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy row")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *networkKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"cycle_view": &k.CycleView,
		"filter":     &k.Filter,
		"sort_name":  &k.SortName,
		"sort_rx":    &k.SortRx,
		"sort_tx":    &k.SortTx,
		"sort_port":  &k.SortPort,
		"sort_state": &k.SortState,
		"sort_local": &k.SortLocal,
		"copy":       &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *networkKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "network", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "network", action)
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
func (k *networkKeys) hints() []key.Binding {
	return []key.Binding{
		k.CycleView, k.Copy, k.Filter, k.SortName, k.SortRx, k.SortTx,
		k.SortPort, k.SortState, k.SortLocal,
	}
}

// network is the Network screen: the interfaces, listening ports and
// connections listings of m5b's collectors, cycled by `v`, with
// per-view filter, sort and cursor-keeping reapply. Read-only by
// design (ARCHITECTURE.md §7): no modal, no actions.
type network struct {
	net     core.NetLister
	socks   core.SocketLister
	theme   theme.Theme
	tracker collectors.NetTracker

	keys networkKeys

	// copier writes the selected row to the clipboard; tests inject a
	// recorder and demo mode a no-op. copy is the shared transient note.
	copier Copier
	copy   copyNote

	// The two chain intervals, one per self-armed cadence; the three
	// per-listing lastGood instants are the keeps-last-good
	// bookkeeping of §5: a failed half keeps its listing standing and
	// the status line ages it.
	ifaceInterval     time.Duration
	sockInterval      time.Duration
	netLastGood       time.Time
	listenersLastGood time.Time
	connsLastGood     time.Time

	interfaces []core.NetworkInterface // last collected round, rates filled by tracker
	listeners  []core.ListenPort
	conns      []core.Connection

	view netView // which listing the table renders

	ifaceView []core.NetworkInterface // sorted and filtered slice backing the table
	portView  []core.ListenPort
	connView  []core.Connection

	table     table.Model
	filter    textinput.Model
	filtering bool

	ifaceSort ifaceSortKey
	ifaceDesc bool

	portDesc bool // the ports view has a single sort column: port

	connSort connSortKey
	connDesc bool

	lastNet time.Time // start of the previous interfaces round, tracker's window anchor

	// now is the screen's clock: it stamps each round's start instant
	// (the tracker's window anchor) and the last-good bookkeeping.
	// Tests pin it so the rate window is exact instead of riding the
	// wall clock, which race-mode timing would widen.
	now func() time.Time

	netLoaded, listenersLoaded, connsLoaded bool
	netErr, listenErr, connErr              error

	lastWidth int
}

// NewNetwork builds the network screen listing interfaces through net
// and sockets through socks, rendering with th. All() passes the live
// collectors.System for both ports and both chain intervals; tests
// inject fakes (ARCHITECTURE.md §2: the UI consumes ports). A
// non-positive interval falls back to that chain's built-in §3
// default. overrides are the screen's entries of the config's
// screen_keys section.
func NewNetwork(net core.NetLister, socks core.SocketLister, th theme.Theme, ifaceInterval, sockInterval time.Duration,
	overrides map[string]string) Screen {
	return newNetwork(net, socks, th, ifaceInterval, sockInterval, overrides)
}

// newNetwork is the concrete constructor; tests use it for white-box
// state assertions.
func newNetwork(net core.NetLister, socks core.SocketLister, th theme.Theme, ifaceInterval, sockInterval time.Duration,
	overrides map[string]string) *network {
	if ifaceInterval <= 0 {
		ifaceInterval = defaultNetInterval
	}
	if sockInterval <= 0 {
		sockInterval = defaultSocksInterval
	}
	filter := input.NewFilter(th)
	filter.Prompt = "/"
	filter.CharLimit = 64
	filter.Width = 30

	tbl := table.New(
		table.WithColumns(ifaceColumnsFor(80)),
		table.WithFocused(true),
		table.WithKeyMap(navKeyMap()),
		table.WithStyles(tableStyles(th)),
	)

	keys := defaultNetworkKeys()
	_ = keys.apply(overrides)

	return &network{
		net:    net,
		socks:  socks,
		theme:  th,
		table:  tbl,
		filter: filter,
		keys:   keys,
		copier: DefaultCopier,
		// Name is the natural first sort of an interface listing: a
		// stable, predictable baseline; the rates are one keypress
		// away and start descending (attention direction).
		ifaceSort: ifaceSortName,
		// The connections ladder reads best ascending: live
		// conversations at the top, the TIME_WAIT backlog last.
		connSort:      connSortState,
		lastWidth:     -1,
		ifaceInterval: ifaceInterval,
		sockInterval:  sockInterval,
		now:           time.Now,
	}
}

// ifaceColumnsFor lays out the interfaces table for a given width;
// the ADDRESSES column absorbs whatever is left (56 cells are fixed).
// RX/TX need 10 cells: format.Bytes renders "100.0 GiB", and a
// narrower column would clip the unit off every interface that moved
// more than 100 GiB since boot. RX/s and TX/s need 10 too — the rate
// cells render "48.8 KiB/s" at scale (the same format.Bytes plus
// "/s"), and the m5a SIZE column lesson applies: the column fits the
// format, not the other way round.
func ifaceColumnsFor(width int) []table.Column {
	addrs := width - 56 - 7 // 56 fixed + 7 gutter cells
	if addrs < 8 {
		addrs = 8
	}
	return []table.Column{
		{Title: "IFACE", Width: 10},
		{Title: "STATE", Width: 6},
		{Title: "ADDRESSES", Width: addrs},
		{Title: "RX", Width: 10},
		{Title: "TX", Width: 10},
		{Title: "RX/s", Width: 10},
		{Title: "TX/s", Width: 10},
	}
}

// portColumnsFor lays out the ports table for a given width; the ADDR
// column absorbs what is left (40 fixed + 5 gutter cells).
func portColumnsFor(width int) []table.Column {
	addr := width - 40 - 5
	if addr < 8 {
		addr = 8
	}
	return []table.Column{
		{Title: "PROTO", Width: 6},
		{Title: "ADDR", Width: addr},
		{Title: "PORT", Width: 6},
		{Title: "PID", Width: 8},
		{Title: "PROCESS", Width: 20},
	}
}

// connColumnsFor lays out the connections table for a given width;
// the REMOTE column absorbs what is left (46 fixed + 4 gutter cells) so LOCAL and
// STATE keep room for a v6 endpoint and a state name.
func connColumnsFor(width int) []table.Column {
	remote := width - 46 - 4
	if remote < 8 {
		remote = 8
	}
	return []table.Column{
		{Title: "PROTO", Width: 6},
		{Title: "LOCAL", Width: 28},
		{Title: "REMOTE", Width: remote},
		{Title: "STATE", Width: 12},
	}
}

// columnsFor returns the active view's column set.
func (s *network) columnsFor(width int) []table.Column {
	switch s.view {
	case netPorts:
		return portColumnsFor(width)
	case netConnections:
		return connColumnsFor(width)
	default:
		return ifaceColumnsFor(width)
	}
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (s *network) setCopier(copier Copier) {
	if copier != nil {
		s.copier = copier
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
func (s *network) SetTheme(th theme.Theme) {
	s.theme = th
	s.table.SetStyles(tableStyles(th))
}

// Init starts BOTH chains: the first interfaces and sockets rounds
// collect immediately, and the two self-armed ticks schedule the
// next rounds of each cadence.
func (s *network) Init() tea.Cmd {
	return tea.Batch(s.collectNet(), s.collectSocks(), s.tickNet(), s.tickSock())
}

// tickNet schedules the next self-armed tick of the interfaces chain
// on its configured cadence. The chain dies naturally while the screen
// is inactive — the router delivers netTickMsg to the ACTIVE screen
// only, so nobody re-arms it — and Init restarts it on re-entry (the
// §5 cancellable-on-switch story, same as the services and logs
// screens). tickSock below is its own chain: each cadence dies and
// revives independently of the other.
func (s *network) tickNet() tea.Cmd {
	return tea.Tick(s.ifaceInterval, func(time.Time) tea.Msg {
		return netTickMsg{}
	})
}

// tickSock schedules the next self-armed tick of the sockets chain on
// its configured cadence.
func (s *network) tickSock() tea.Cmd {
	return tea.Tick(s.sockInterval, func(time.Time) tea.Msg {
		return sockTickMsg{}
	})
}

// Update stores collection rounds and re-arms whichever cadence fired.
// The shell's global RefreshMsg (the 2 s cadence of the dashboard and
// processes screens) is deliberately ignored: Network runs its own two
// chains (ARCHITECTURE.md §3).
func (s *network) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case netTickMsg:
		return s, tea.Batch(s.collectNet(), s.tickNet())
	case sockTickMsg:
		return s, tea.Batch(s.collectSocks(), s.tickSock())
	case netDataMsg:
		s.netErr = msg.err
		if msg.err == nil {
			// The tracker's window runs from the previous round's
			// start to this one's; a first round (or a clock that
			// went backwards) only baselines, per NetTracker's
			// zero-elapsed contract.
			var elapsed time.Duration
			if !s.lastNet.IsZero() {
				elapsed = msg.at.Sub(s.lastNet)
			}
			s.interfaces = s.tracker.Refresh(msg.ifaces, elapsed)
			s.lastNet = msg.at
			s.netLoaded = true
			s.netLastGood = s.now()
		}
		// Only the active view's rows need re-deriving: the other
		// half's cadence must not re-filter, re-sort and re-row the
		// whole connections listing while the interfaces view is on
		// screen. Cycling views reapplies the new active view from the
		// latest round.
		if s.view == netInterfaces {
			s.reapply()
		}
	case sockDataMsg:
		s.listenErr = msg.listenErr
		s.connErr = msg.connErr
		if msg.listenErr == nil {
			s.listeners = msg.listeners
			s.listenersLoaded = true
			s.listenersLastGood = s.now()
		}
		if msg.connErr == nil {
			s.conns = msg.connections
			s.connsLoaded = true
			s.connsLastGood = s.now()
		}
		if s.view != netInterfaces {
			s.reapply()
		}
	case copyClearMsg:
		s.copy.clear(msg)
	}
	return s, nil
}

// collectNet gathers the interface listing asynchronously, stamping
// the round's start instant so the tracker's window is measured from
// collection start, not from message arrival — a stalled UI frame
// must not widen the rate window.
func (s *network) collectNet() tea.Cmd {
	return func() tea.Msg {
		at := s.now()
		ifaces, err := s.net.Interfaces()
		return netDataMsg{at: at, ifaces: ifaces, err: err}
	}
}

// collectSocks gathers BOTH socket listings asynchronously; the round
// rides back as one sockDataMsg that feeds the ports and connections
// views — toggling `v` re-renders the other listing of the same
// snapshot instead of collecting it on demand.
func (s *network) collectSocks() tea.Cmd {
	return func() tea.Msg {
		msg := sockDataMsg{}
		msg.listeners, msg.listenErr = s.socks.Listeners()
		msg.connections, msg.connErr = s.socks.Connections()
		return msg
	}
}

// UpdateKey applies the screen's keymap, which shadows the global
// one per key (ARCHITECTURE.md §6: q quits, ? helps, tab cycles —
// those still fall through; the view, filter and sort keys are
// claimed here). Filter mode is exclusive: while open it consumes
// every key. The view cycle and the filter key are shared by all
// three views; the sort bindings belong to their view, so a keypress
// means what the visible table says it means.
func (s *network) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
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
	case key.Matches(msg, s.keys.CycleView):
		s.cycleView()
		return s, nil, true
	case key.Matches(msg, s.keys.Copy):
		return s, s.copySelected(), true
	case key.Matches(msg, s.keys.Filter):
		s.filtering = true
		s.filter.Focus()
		return s, nil, true
	}

	// esc first clears an applied filter; a second esc then falls through
	// to the shell. Closing the input itself keeps the filter applied, so
	// clearing is an explicit second step instead of a silent loss (the
	// storage screen's story).
	if msg.String() == "esc" && strings.TrimSpace(s.filter.Value()) != "" {
		s.filter.SetValue("")
		s.reapply()
		return s, nil, true
	}

	switch s.view {
	case netPorts:
		if key.Matches(msg, s.keys.SortPort) {
			s.portDesc = !s.portDesc
			s.reapply()
			s.landOnFirstRow()
			return s, nil, true
		}
	case netConnections:
		switch {
		case key.Matches(msg, s.keys.SortState):
			s.applyConnSort(connSortState)
		case key.Matches(msg, s.keys.SortLocal):
			s.applyConnSort(connSortLocal)
		default:
			return s.claimNav(msg)
		}
		return s, nil, true
	default:
		switch {
		case key.Matches(msg, s.keys.SortName):
			s.applyIfaceSort(ifaceSortName)
		case key.Matches(msg, s.keys.SortRx):
			s.applyIfaceSort(ifaceSortRx)
		case key.Matches(msg, s.keys.SortTx):
			s.applyIfaceSort(ifaceSortTx)
		default:
			return s.claimNav(msg)
		}
		return s, nil, true
	}
	return s.claimNav(msg)
}

// copySelected writes the cursor's row of the active view to the injected
// clipboard as one tab-separated line of full values and arms the transient
// note. An empty listing is a no-op.
func (s *network) copySelected() tea.Cmd {
	switch s.view {
	case netPorts:
		idx, ok := selectedIndex(s.table.Cursor(), len(s.portView))
		if !ok {
			return nil
		}
		if s.copier != nil {
			s.copier(portCopyText(s.portView[idx]))
		}
	case netConnections:
		idx, ok := selectedIndex(s.table.Cursor(), len(s.connView))
		if !ok {
			return nil
		}
		if s.copier != nil {
			s.copier(connCopyText(s.connView[idx]))
		}
	default:
		idx, ok := selectedIndex(s.table.Cursor(), len(s.ifaceView))
		if !ok {
			return nil
		}
		if s.copier != nil {
			s.copier(ifaceCopyText(s.ifaceView[idx]))
		}
	}
	return s.copy.arm()
}

// ifaceCopyText renders one interface row as plain text in the table's
// column order, keeping addresses whole instead of clipped.
func ifaceCopyText(ifi core.NetworkInterface) string {
	state := "down"
	if ifi.Up {
		state = "up"
	}
	return strings.Join([]string{
		ifi.Name,
		state,
		strings.Join(ifi.Addrs, ","),
		format.Bytes(ifi.Rx),
		format.Bytes(ifi.Tx),
		rateCell(ifi.RxRate),
		rateCell(ifi.TxRate),
	}, "\t")
}

// portCopyText renders one listener row as plain text in the table's column
// order, with the same resolved-owner "-" convention as the table.
func portCopyText(p core.ListenPort) string {
	pid, process := "-", "-"
	if p.PID > 0 {
		pid = strconv.Itoa(p.PID)
		process = p.Process
	}
	return strings.Join([]string{
		p.Proto, sockAddr(p.Addr), strconv.Itoa(int(p.Port)), pid, process,
	}, "\t")
}

// connCopyText renders one connection row as plain text in the table's
// column order, with bracketed IPv6 endpoints like the table cells.
func connCopyText(c core.Connection) string {
	return strings.Join([]string{
		c.Proto,
		sockEndpoint(c.LocalAddr, c.LocalPort),
		sockEndpoint(c.RemoteAddr, c.RemotePort),
		c.State,
	}, "\t")
}

// claimNav offers the key to the table's navigation bindings only;
// every other key falls through to the global keymap (the §6
// per-key shadowing rule, not wholesale).
func (s *network) claimNav(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	km := s.table.KeyMap
	if !key.Matches(msg, km.LineUp, km.LineDown, km.PageUp, km.PageDown,
		km.HalfPageUp, km.HalfPageDown, km.GotoTop, km.GotoBottom) {
		return s, nil, false
	}
	var cmd tea.Cmd
	s.table, cmd = s.table.Update(msg)
	return s, cmd, true
}

// netTableTop is the content-pane row where the table starts: row 0
// belongs to the view switcher, so mouse rows offset by one.
const netTableTop = 1

// UpdateMouse handles the wheel and left clicks on the table. The wheel
// moves the selection by tableWheelStep rows, clamped at both ends —
// the exact navigation the arrow keys offer — and a left press selects
// the clicked row, the same parity. The switcher above the table and
// the filter/status lines below it keep their own rows, so presses
// there fall through to the shell.
func (s *network) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	event := tea.MouseEvent(msg)
	if event.X < 0 || event.Y < netTableTop {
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
		// The table owns its header plus the viewport rows; the rows
		// below it belong to the filter and status lines.
		if event.Y > s.table.Height()+netTableTop {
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
	row, ok := tableRowAt(s.table, s.columnsFor(s.lastWidth), event.X, event.Y-netTableTop)
	if !ok {
		return s, nil, false
	}
	// Move by the delta instead of SetCursor: the widget's SetCursor
	// recomputes the window around the new cursor, while the move methods
	// keep the visible window stable.
	s.scrollRows(row - s.table.Cursor())
	return s, nil, true
}

// scrollRows moves the table selection by delta rows; the widget clamps
// at both ends. An empty listing ignores the move.
func (s *network) scrollRows(delta int) {
	if delta == 0 || len(s.table.Rows()) == 0 {
		return
	}
	if delta > 0 {
		s.table.MoveDown(delta)
		return
	}
	s.table.MoveUp(-delta)
}

// cycleView advances the rendered listing: `v` walks interfaces →
// ports → connections. The three views carry different column sets,
// and bubbles' UpdateViewport renders the rows it holds against the
// columns it holds — a row with more cells than the active column
// set panics on the extra cell — so the rows clear before the column
// swap and reapply() rebuilds them for the new view (m5a's SetColumns
// discovery). The cursor lands at the top: the three views list
// different entities, so there is no row identity to preserve across
// the cycle.
func (s *network) cycleView() {
	s.view = (s.view + 1) % netViewCount
	s.table.SetRows(nil)                          // old-shaped rows must not meet the new columns
	s.table.SetColumns(s.columnsFor(s.lastWidth)) // safe on an empty table
	s.reapply()                                   // rows for the new view, cursor to the top
}

// applyIfaceSort switches the interfaces sort column, flipping the
// direction when the same key repeats. Name starts ascending; the
// rate sorts start descending — the attention direction, busiest
// interface first.
func (s *network) applyIfaceSort(k ifaceSortKey) {
	if s.ifaceSort == k {
		s.ifaceDesc = !s.ifaceDesc
	} else {
		s.ifaceSort = k
		s.ifaceDesc = k != ifaceSortName
	}
	s.reapply()
	s.landOnFirstRow()
}

// applyConnSort switches the connections sort column, flipping the
// direction when the same key repeats; both columns read best
// ascending first.
func (s *network) applyConnSort(k connSortKey) {
	if s.connSort == k {
		s.connDesc = !s.connDesc
	} else {
		s.connSort = k
		s.connDesc = false
	}
	s.reapply()
	s.landOnFirstRow()
}

// landOnFirstRow parks the cursor on the first row of a freshly sorted
// view: the new order is what the sort key asked to see, so the cursor
// lands at its top instead of riding a stale row identity deep into the
// list (the processes and services readability rule).
func (s *network) landOnFirstRow() {
	if len(s.table.Rows()) == 0 {
		return
	}
	// SetCursor(0) recomputes the widget's window around the new first
	// row and anchorTableCursor normalizes its private offset.
	s.table.SetCursor(0)
	anchorTableCursor(&s.table)
}

// reapply re-derives the displayed rows of the ACTIVE view from the
// last rounds, the filter and the sort, keeping the cursor on the
// same row identity when possible: the interface name, the
// (proto, addr, port) of a listener, the full row tuple of a
// connection. The cursor can sit outside the view (an empty table
// parks bubbles' cursor at -1), so bounds-check before reading the
// identity row (m5a's discovery).
func (s *network) reapply() {
	switch s.view {
	case netPorts:
		var keep core.ListenPort
		if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.portView) {
			keep = s.portView[cursor]
		}
		s.portView = s.filterAndSortPorts()
		s.table.SetRows(s.rowsFor(s.lastWidth))
		if idx := indexOfPort(s.portView, keep); idx >= 0 {
			s.table.SetCursor(idx)
		} else {
			s.table.SetCursor(0)
		}
	case netConnections:
		var keep core.Connection
		if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.connView) {
			keep = s.connView[cursor]
		}
		s.connView = s.filterAndSortConns()
		s.table.SetRows(s.rowsFor(s.lastWidth))
		if idx := indexOfConn(s.connView, keep); idx >= 0 {
			s.table.SetCursor(idx)
		} else {
			s.table.SetCursor(0)
		}
	default:
		name := ""
		if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.ifaceView) {
			name = s.ifaceView[cursor].Name
		}
		s.ifaceView = s.filterAndSortIfaces()
		s.table.SetRows(s.rowsFor(s.lastWidth))
		if idx := indexOfIface(s.ifaceView, name); idx >= 0 {
			s.table.SetCursor(idx)
		} else {
			s.table.SetCursor(0)
		}
	}
	anchorTableCursor(&s.table)
}

// filterAndSortIfaces narrows the collected listing to rows whose name
// or addresses contain the filter query (case-insensitive substring),
// then sorts the survivors by the active column: name, receive rate
// or transmit rate, with the name as the alphabetical tie-break.
func (s *network) filterAndSortIfaces() []core.NetworkInterface {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.NetworkInterface, 0, len(s.interfaces))
	for _, ifi := range s.interfaces {
		if query != "" && !ifaceMatches(ifi, query) {
			continue
		}
		out = append(out, ifi)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := func() bool {
			switch s.ifaceSort {
			case ifaceSortRx:
				if a.RxRate != b.RxRate {
					return a.RxRate < b.RxRate
				}
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			case ifaceSortTx:
				if a.TxRate != b.TxRate {
					return a.TxRate < b.TxRate
				}
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			default:
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
		}()
		if s.ifaceDesc {
			return !less && !equalIfaceRow(a, b, s.ifaceSort)
		}
		return less
	})
	return out
}

// ifaceMatches reports whether a filter query hits an interface's
// name or any of its addresses.
func ifaceMatches(ifi core.NetworkInterface, query string) bool {
	if strings.Contains(strings.ToLower(ifi.Name), query) {
		return true
	}
	for _, addr := range ifi.Addrs {
		if strings.Contains(strings.ToLower(addr), query) {
			return true
		}
	}
	return false
}

// filterAndSortPorts narrows the collected listeners to rows whose
// protocol, address or process name contains the filter query, then
// sorts by port; the single sort column ties on the endpoint so the
// desc flip is a full reversal.
func (s *network) filterAndSortPorts() []core.ListenPort {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.ListenPort, 0, len(s.listeners))
	for _, p := range s.listeners {
		if query != "" &&
			!strings.Contains(strings.ToLower(p.Proto), query) &&
			!strings.Contains(strings.ToLower(p.Addr), query) &&
			!strings.Contains(strings.ToLower(p.Process), query) {
			continue
		}
		out = append(out, p)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := a.Port < b.Port
		if a.Port == b.Port {
			less = sockKey(a.Proto, a.Addr, int(a.Port)) < sockKey(b.Proto, b.Addr, int(b.Port))
		}
		if s.portDesc {
			return !less && !equalPortRow(a, b)
		}
		return less
	})
	return out
}

// filterAndSortConns narrows the collected connections to rows whose
// protocol, local endpoint, remote endpoint or state contains the
// filter query, then sorts the survivors by the active column: the
// state attention ladder or the local endpoint.
func (s *network) filterAndSortConns() []core.Connection {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.Connection, 0, len(s.conns))
	for _, c := range s.conns {
		if query != "" &&
			!strings.Contains(strings.ToLower(c.Proto), query) &&
			!strings.Contains(strings.ToLower(sockEndpoint(c.LocalAddr, c.LocalPort)), query) &&
			!strings.Contains(strings.ToLower(sockEndpoint(c.RemoteAddr, c.RemotePort)), query) &&
			!strings.Contains(strings.ToLower(c.State), query) {
			continue
		}
		out = append(out, c)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := func() bool {
			switch s.connSort {
			case connSortLocal:
				return sockKey(a.Proto, a.LocalAddr, int(a.LocalPort)) <
					sockKey(b.Proto, b.LocalAddr, int(b.LocalPort))
			default: // connSortState: the attention ladder first,
				// the local endpoint as the tie-break per rung.
				if ra, rb := connRank(a.State), connRank(b.State); ra != rb {
					return ra < rb
				}
				return sockKey(a.Proto, a.LocalAddr, int(a.LocalPort)) <
					sockKey(b.Proto, b.LocalAddr, int(b.LocalPort))
			}
		}()
		if s.connDesc {
			return !less && !equalConnRow(a, b, s.connSort)
		}
		return less
	})
	return out
}

// connRank maps a connection state to its rank under the state sort.
// The comparator is an attention bias, mirroring the services screen's
// attentionRank: live conversations come first — ESTABLISHED, and
// CONNECTED, UDP's label for the same thing — then handshakes in
// flight, then the closing family, then the TIME_WAIT backlog, then
// closed sockets, and anything untranslatable last. Ascending puts
// live traffic at the top of the table; the desc flip inverts the
// whole ladder, tie-breaks included.
func connRank(state string) int {
	switch state {
	case "ESTABLISHED", "CONNECTED":
		return 0
	case "SYN_SENT", "SYN_RECV":
		return 1
	case "FIN_WAIT1", "FIN_WAIT2", "CLOSE_WAIT", "LAST_ACK", "CLOSING":
		return 2
	case "TIME_WAIT":
		return 3
	case "CLOSE":
		return 4
	default:
		return 5
	}
}

// sockKey renders one sortable identity string for an endpoint.
func sockKey(proto, addr string, port int) string {
	return proto + " " + addr + " " + strconv.Itoa(port)
}

// equalIfaceRow reports whether two interface rows tie on the active
// sort column; stable order keeps the listing order for ties.
func equalIfaceRow(a, b core.NetworkInterface, k ifaceSortKey) bool {
	if !strings.EqualFold(a.Name, b.Name) {
		return false
	}
	switch k {
	case ifaceSortRx:
		return a.RxRate == b.RxRate
	case ifaceSortTx:
		return a.TxRate == b.TxRate
	default:
		return true
	}
}

// equalPortRow reports whether two listener rows tie on the port
// sort column (same endpoint, different owner).
func equalPortRow(a, b core.ListenPort) bool {
	return a.Port == b.Port && sockKey(a.Proto, a.Addr, int(a.Port)) == sockKey(b.Proto, b.Addr, int(b.Port))
}

// equalConnRow reports whether two connection rows tie on the active
// sort column; the state sort ties on rank and local endpoint.
func equalConnRow(a, b core.Connection, k connSortKey) bool {
	switch k {
	case connSortState:
		return connRank(a.State) == connRank(b.State) &&
			sockKey(a.Proto, a.LocalAddr, int(a.LocalPort)) == sockKey(b.Proto, b.LocalAddr, int(b.LocalPort))
	default:
		return sockKey(a.Proto, a.LocalAddr, int(a.LocalPort)) == sockKey(b.Proto, b.LocalAddr, int(b.LocalPort))
	}
}

func indexOfIface(ifaces []core.NetworkInterface, name string) int {
	for i, ifi := range ifaces {
		if ifi.Name == name {
			return i
		}
	}
	return -1
}

func indexOfPort(ports []core.ListenPort, keep core.ListenPort) int {
	for i, p := range ports {
		if p.Proto == keep.Proto && p.Addr == keep.Addr && p.Port == keep.Port {
			return i
		}
	}
	return -1
}

func indexOfConn(conns []core.Connection, keep core.Connection) int {
	for i, c := range conns {
		if c == keep {
			return i
		}
	}
	return -1
}

// rateCell renders one bytes-per-second cell in the "%.1f B/s" shape
// below 1 KiB/s, and format.Bytes plus "/s" above, so a saturating
// link reads "48.8 KiB/s" instead of an unreadable eight-digit B/s
// figure. The byte count rounds to the nearest whole byte first —
// truncation would drop 4095.9 back under the KiB boundary — and the
// 10-cell columns clip whatever still does not fit.
func rateCell(rate float64) string {
	if rate < 1024 {
		return fmt.Sprintf("%.1f B/s", rate)
	}
	return format.Bytes(uint64(rate+0.5)) + "/s"
}

// sockAddr renders a bare socket address the way ss does: IPv6
// addresses bracketed, IPv4 and wildcards plain.
func sockAddr(addr string) string {
	if strings.Contains(addr, ":") {
		return "[" + addr + "]"
	}
	return addr
}

// sockEndpoint renders one address:port endpoint the way ss does,
// brackets included for IPv6.
func sockEndpoint(addr string, port uint16) string {
	if strings.Contains(addr, ":") {
		return fmt.Sprintf("[%s]:%d", addr, port)
	}
	return fmt.Sprintf("%s:%d", addr, port)
}

// ifaceRowsFor renders the displayed interfaces as table rows
// clipped to their column widths: counters as format.Bytes, rates via
// rateCell, addresses comma-joined in the slack column.
func ifaceRowsFor(ifaces []core.NetworkInterface, width int) []table.Row {
	cols := ifaceColumnsFor(width)
	rows := make([]table.Row, 0, len(ifaces))
	for _, ifi := range ifaces {
		state := "down"
		if ifi.Up {
			state = "up"
		}
		rows = append(rows, table.Row{
			clip(ifi.Name, cols[0].Width),
			clip(state, cols[1].Width),
			clip(strings.Join(ifi.Addrs, ","), cols[2].Width),
			clip(format.Bytes(ifi.Rx), cols[3].Width),
			clip(format.Bytes(ifi.Tx), cols[4].Width),
			clip(rateCell(ifi.RxRate), cols[5].Width),
			clip(rateCell(ifi.TxRate), cols[6].Width),
		})
	}
	return rows
}

// portRowsFor renders the displayed listeners as table rows, clipped.
// An unresolved owner — another user's socket, or the kernel's —
// reads "-" in both columns rather than the misleading "0".
func portRowsFor(ports []core.ListenPort, width int) []table.Row {
	cols := portColumnsFor(width)
	rows := make([]table.Row, 0, len(ports))
	for _, p := range ports {
		pid, process := "-", "-"
		if p.PID > 0 {
			pid = strconv.Itoa(p.PID)
			process = p.Process
		}
		rows = append(rows, table.Row{
			clip(p.Proto, cols[0].Width),
			clip(sockAddr(p.Addr), cols[1].Width),
			clip(strconv.Itoa(int(p.Port)), cols[2].Width),
			clip(pid, cols[3].Width),
			clip(process, cols[4].Width),
		})
	}
	return rows
}

// connRowsFor renders the displayed connections as table rows,
// clipped, with both endpoints in ss's bracketed form.
func connRowsFor(conns []core.Connection, width int) []table.Row {
	cols := connColumnsFor(width)
	rows := make([]table.Row, 0, len(conns))
	for _, c := range conns {
		rows = append(rows, table.Row{
			clip(c.Proto, cols[0].Width),
			clip(sockEndpoint(c.LocalAddr, c.LocalPort), cols[1].Width),
			clip(sockEndpoint(c.RemoteAddr, c.RemotePort), cols[2].Width),
			clip(c.State, cols[3].Width),
		})
	}
	return rows
}

// Title implements Screen.
func (s *network) Title() string { return "Network" }

// Hints implements Screen: the network keymap as the help overlay
// shows it below the global section.
func (s *network) Hints() []key.Binding {
	return s.keys.hints()
}

// renderNetTab renders one switcher tab. The active tab carries the
// primary background and a ▸ marker, so the current view reads with or
// without color; both markers occupy two cells, keeping the bar from
// shifting as the active tab moves.
func renderNetTab(v netView, active bool, th theme.Theme) string {
	marker := "  "
	style := lipgloss.NewStyle().Foreground(th.Muted).Padding(0, 1)
	if active {
		marker = "▸ "
		style = lipgloss.NewStyle().
			Background(th.Primary).
			Foreground(th.Background).
			Bold(true).
			Padding(0, 1)
	}
	return style.Render(marker + v.label())
}

// viewBar renders the view switcher above the table: all three listings
// with the active one marked, plus the configured cycle key. When the
// pane is too narrow for the full bar it degrades to the active tab
// alone, so the active view can never be clipped away with the trailing
// tabs.
func (s *network) viewBar(width int, muted lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	parts := make([]string, 0, netViewCount)
	for _, v := range []netView{netInterfaces, netPorts, netConnections} {
		parts = append(parts, renderNetTab(v, v == s.view, s.theme))
	}
	key := s.keys.CycleView.Help().Key
	full := strings.Join(parts, " ")
	if line := full + "  " + muted.Render(key+" next view"); lipgloss.Width(line) <= width {
		return line
	}
	if lipgloss.Width(full) <= width {
		return full
	}
	active := renderNetTab(s.view, true, s.theme)
	position := muted.Render(fmt.Sprintf(" %d/%d", int(s.view)+1, netViewCount))
	if line := active + position + "  " + muted.Render(key+" next"); lipgloss.Width(line) <= width {
		return line
	}
	if line := active + position; lipgloss.Width(line) <= width {
		return line
	}
	return ansi.Truncate(active, width, "…")
}

// activeState reports the active view's first-round state and row
// count, the pair the empty-state guard needs.
func (s *network) activeState() (loaded bool, rowCount int) {
	switch s.view {
	case netPorts:
		return s.listenersLoaded, len(s.portView)
	case netConnections:
		return s.connsLoaded, len(s.connView)
	default:
		return s.netLoaded, len(s.ifaceView)
	}
}

// emptyMessage names why the active view is empty: no round listed
// anything, or the active filter kept none.
func (s *network) emptyMessage() string {
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		return fmt.Sprintf("no %s match %q", s.view, q)
	}
	return fmt.Sprintf("no %s collected", s.view)
}

// View renders the view switcher, the active table with a filter line
// and a status line.
func (s *network) View(width, height int) string {
	if width != s.lastWidth {
		s.lastWidth = width
		s.table.SetColumns(s.columnsFor(width))
		s.table.SetWidth(width)
		// Column widths changed: the rows must be reclipped.
		s.table.SetRows(s.rowsFor(s.lastWidth))
	}

	body := height - 2 // view switcher + status line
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
	if loaded, rowCount := s.activeState(); loaded && rowCount == 0 && body > 1 {
		tableView = emptyTableView(tableView, body, s.emptyMessage(), width, muted)
	}

	lines := []string{s.viewBar(width, muted), tableView}
	if s.filtering {
		lines = append(lines, s.filter.View())
	}
	lines = append(lines, s.statusLine(muted, danger))

	// The table renders its own rows; the switcher and status line are
	// plain, so the composed height matches height by construction.
	if height > 0 && len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// rowsFor renders the active view's rows.
func (s *network) rowsFor(width int) []table.Row {
	switch s.view {
	case netPorts:
		return portRowsFor(s.portView, width)
	case netConnections:
		return connRowsFor(s.connView, width)
	default:
		return ifaceRowsFor(s.ifaceView, width)
	}
}

// statusLine composes the one-line footer: the ACTIVE view's
// collection error first — with the muted age of that half's listing
// still on screen while it stays (§5's keeps-last-good state) — its
// muted collecting state until the first round lands, else the view's
// listing summary with sort direction and the active filter. Each view
// reads its own half's state — a failed interfaces round never blanks
// the ports listing.
func (s *network) statusLine(muted, danger lipgloss.Style) string {
	var err error
	var loaded bool
	var lastGood time.Time
	var summary string
	switch s.view {
	case netPorts:
		err, loaded, lastGood = s.listenErr, s.listenersLoaded, s.listenersLastGood
		summary = fmt.Sprintf("%d ports · sort port %s", len(s.portView), sortArrow(s.portDesc))
	case netConnections:
		err, loaded, lastGood = s.connErr, s.connsLoaded, s.connsLastGood
		summary = fmt.Sprintf("%d connections · sort %s %s", len(s.connView), s.connSort, sortArrow(s.connDesc))
	default:
		err, loaded, lastGood = s.netErr, s.netLoaded, s.netLastGood
		summary = fmt.Sprintf("%d interfaces · sort %s %s", len(s.ifaceView), s.ifaceSort, sortArrow(s.ifaceDesc))
	}

	if err != nil {
		return appendCopyNote(errStatus(err, lastGood, muted, danger), s.copy.status, muted)
	}
	if !loaded {
		return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
	}
	parts := []string{muted.Render(summary)}
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		parts = append(parts, muted.Render(fmt.Sprintf("filter %q", q)))
	}
	return appendCopyNote(strings.Join(parts, " · "), s.copy.status, muted)
}
