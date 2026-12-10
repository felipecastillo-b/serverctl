package screens

import (
	"fmt"
	"maps"
	"math"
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

	"github.com/felipecastillo-b/serverctl/internal/core"
	"github.com/felipecastillo-b/serverctl/internal/ui/format"
	"github.com/felipecastillo-b/serverctl/internal/ui/input"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// defaultStorageInterval is the Storage refresh cadence of
// ARCHITECTURE.md §3: 30 s, the slowest module tick — mounts and disk
// geometry rarely change and every round walks all of /proc/mounts
// with a statfs per row, which is not a 2 s job. It is the built-in
// default the config `intervals.storage` override replaces.
const defaultStorageInterval = 30 * time.Second

// storageTickMsg re-arms one round of the screen's own cadence.
type storageTickMsg struct{}

// storageDataMsg carries one collection round: BOTH listings — the
// views share a single round, so toggling between them re-renders
// without re-collecting — with each list carrying its own error, one
// failed half never blanks the other.
type storageDataMsg struct {
	filesystems []core.Partition
	fsErr       error
	disks       []core.Disk
	diskErr     error
}

// storageView is which half of the round the table renders.
type storageView int

const (
	storageFilesystems storageView = iota
	storageDisks
)

func (v storageView) String() string {
	if v == storageDisks {
		return "disks"
	}
	return "filesystems"
}

// fsSortKey names the column the filesystems table is ordered by.
type fsSortKey int

const (
	// fsSortUse is the default: the attention sort, fullest
	// filesystem first — the storage analogue of the services
	// screen's failed-units-first ladder.
	fsSortUse fsSortKey = iota
	fsSortMount
	fsSortSize
)

func (k fsSortKey) String() string {
	switch k {
	case fsSortMount:
		return "mount"
	case fsSortSize:
		return "size"
	default:
		return "use"
	}
}

// storageKeys holds the configurable actions of the Storage screen.
type storageKeys struct {
	ToggleView, Filter, SortUse, SortMount, SortSize, SortName, Copy key.Binding
}

// defaultStorageKeys returns the built-in storage bindings.
func defaultStorageKeys() storageKeys {
	return storageKeys{
		ToggleView: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "disks/filesystems view")),
		Filter:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		SortUse:    key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "sort by use%")),
		SortMount:  key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "sort by mount")),
		SortSize:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort by size")),
		SortName:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "sort by name (disks)")),
		Copy:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy row")),
	}
}

// slots maps the config action names of the screen_keys section to their
// bindings.
func (k *storageKeys) slots() map[string]*key.Binding {
	return map[string]*key.Binding{
		"toggle_view": &k.ToggleView,
		"filter":      &k.Filter,
		"sort_use":    &k.SortUse,
		"sort_mount":  &k.SortMount,
		"sort_size":   &k.SortSize,
		"sort_name":   &k.SortName,
		"copy":        &k.Copy,
	}
}

// apply replaces the overridden bindings, keeping each action's help
// description. Every entry is validated before any binding changes, so a
// bad override leaves the defaults intact.
func (k *storageKeys) apply(overrides map[string]string) error {
	slots := k.slots()
	names := slices.Sorted(maps.Keys(slots))
	for _, action := range slices.Sorted(maps.Keys(overrides)) {
		if _, ok := slots[action]; !ok {
			return fmt.Errorf("unknown action %q for screen %q must be one of: %s",
				action, "storage", strings.Join(names, ", "))
		}
		if strings.TrimSpace(overrides[action]) == "" {
			return fmt.Errorf("empty key for screen %q action %q", "storage", action)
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
func (k *storageKeys) hints() []key.Binding {
	return []key.Binding{
		k.ToggleView, k.Copy, k.Filter, k.SortUse, k.SortMount, k.SortSize, k.SortName,
	}
}

// storage is the Storage screen: the mounted-filesystems and block
// device listings collected by m5a's collector, with per-view filter,
// sort and cursor-keeping reapply. Read-only by design
// (ARCHITECTURE.md §7): no modal, no actions.
type storage struct {
	lister core.StorageLister
	theme  theme.Theme

	keys storageKeys

	// copier writes the selected row to the clipboard; tests inject a
	// recorder and demo mode a no-op. copy is the shared transient note.
	copier Copier
	copy   copyNote

	// interval is the screen's own refresh cadence; the per-half
	// lastGood instants are the keeps-last-good bookkeeping of §5: a
	// failed half keeps its listing standing and the status line ages
	// it.
	interval      time.Duration
	fsLastGood    time.Time
	disksLastGood time.Time

	filesystems []core.Partition // last collected round, both halves
	disks       []core.Disk

	view storageView // which half the table renders

	fsView   []core.Partition // sorted and filtered slice backing the table
	diskView []core.Disk

	table     table.Model
	filter    textinput.Model
	filtering bool

	fsSort fsSortKey
	fsDesc bool

	diskDesc bool // the disks view has a single sort column: name

	fsLoaded, disksLoaded bool
	fsErr, diskErr        error

	lastWidth int
}

// NewStorage builds the storage screen listing filesystems and disks
// through lister and rendering with th. All() passes the live
// collectors.System and the resolved storage cadence; tests inject
// fakes (ARCHITECTURE.md §2: the UI consumes ports). A non-positive
// interval falls back to the built-in §3 default. overrides are the
// screen's entries of the config's screen_keys section.
func NewStorage(lister core.StorageLister, th theme.Theme, interval time.Duration,
	overrides map[string]string) Screen {
	return newStorage(lister, th, interval, overrides)
}

// newStorage is the concrete constructor; tests use it for white-box
// state assertions.
func newStorage(lister core.StorageLister, th theme.Theme, interval time.Duration,
	overrides map[string]string) *storage {
	if interval <= 0 {
		interval = defaultStorageInterval
	}
	filter := input.NewFilter(th)
	filter.Prompt = "/"
	filter.CharLimit = 64
	filter.Width = 30

	tbl := table.New(
		table.WithColumns(fsColumnsFor(80)),
		table.WithFocused(true),
		table.WithKeyMap(navKeyMap()),
		table.WithStyles(tableStyles(th)),
	)

	keys := defaultStorageKeys()
	_ = keys.apply(overrides)

	return &storage{
		lister: lister,
		theme:  th,
		table:  tbl,
		filter: filter,
		keys:   keys,
		copier: DefaultCopier,
		// The attention sort is the natural first sort of a storage
		// monitor: the fullest filesystem is the one needing eyes.
		fsSort:    fsSortUse,
		fsDesc:    true,
		lastWidth: -1,
		interval:  interval,
	}
}

// fsColumnsFor lays out the filesystems table for a given width; the
// MOUNT column absorbs whatever is left (60 fixed + 7 gutter cells).
// SIZE/USED/AVAIL need 10 cells: format.Bytes renders "100.0 GiB",
// and a narrower column would clip the unit off every filesystem
// larger than 100 GiB. The numeric columns are right-aligned so their
// digits line up and quantities are comparable at a glance.
func fsColumnsFor(width int) []table.Column {
	mount := width - 60 - 7
	if mount < 8 {
		mount = 8
	}
	return []table.Column{
		{Title: "DEVICE", Width: 16},
		{Title: "MOUNT", Width: mount},
		{Title: "FSTYPE", Width: 8},
		{Title: rightCell("SIZE", 10), Width: 10},
		{Title: rightCell("USED", 10), Width: 10},
		{Title: rightCell("AVAIL", 10), Width: 10},
		{Title: rightCell("USE%", 6), Width: 6},
	}
}

// diskColumnsFor lays out the disks table for a given width; the
// MODEL column absorbs what is left, floored at its nominal 24 cells
// (46 fixed + 6 gutter cells). The numeric columns share the
// filesystems view's right alignment.
func diskColumnsFor(width int) []table.Column {
	model := width - 46 - 6
	if model < 24 {
		model = 24
	}
	return []table.Column{
		{Title: "NAME", Width: 10},
		{Title: "MODEL", Width: model},
		{Title: rightCell("SIZE", 10), Width: 10},
		{Title: rightCell("PARTS", 6), Width: 6},
		{Title: rightCell("READS", 10), Width: 10},
		{Title: rightCell("WRITES", 10), Width: 10},
	}
}

// columnsFor returns the active view's column set.
func (s *storage) columnsFor(width int) []table.Column {
	if s.view == storageDisks {
		return diskColumnsFor(width)
	}
	return fsColumnsFor(width)
}

// setCopier replaces the clipboard writer; All uses it to install the
// injected copier.
func (s *storage) setCopier(copier Copier) {
	if copier != nil {
		s.copier = copier
	}
}

// SetTheme restyles the screen in place after a runtime theme change.
func (s *storage) SetTheme(th theme.Theme) {
	s.theme = th
	s.table.SetStyles(tableStyles(th))
}

// Init collects the first round immediately — both listings in one
// command — and starts the screen's own cadence at the configured
// interval.
func (s *storage) Init() tea.Cmd {
	return tea.Batch(s.collect(), s.tick())
}

// tick schedules the next self-armed storage tick on the configured
// cadence. The chain dies naturally while the screen is inactive —
// the router delivers storageTickMsg to the ACTIVE screen only, so
// nobody re-arms it — and Init restarts it on re-entry (the §5
// cancellable-on-switch story, same as the services and logs screens).
func (s *storage) tick() tea.Cmd {
	return tea.Tick(s.interval, func(time.Time) tea.Msg {
		return storageTickMsg{}
	})
}

// Update stores collection rounds and re-arms the cadence. The
// shell's global RefreshMsg (the 2 s cadence of the dashboard and
// processes screens) is deliberately ignored: Storage refreshes on
// its own 30 s cadence (ARCHITECTURE.md §3).
func (s *storage) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case storageTickMsg:
		return s, tea.Batch(s.collect(), s.tick())
	case storageDataMsg:
		s.fsErr = msg.fsErr
		s.diskErr = msg.diskErr
		if msg.fsErr == nil {
			s.filesystems = msg.filesystems
			s.fsLoaded = true
			s.fsLastGood = time.Now()
		}
		if msg.diskErr == nil {
			s.disks = msg.disks
			s.disksLoaded = true
			s.disksLastGood = time.Now()
		}
		s.reapply()
	case copyClearMsg:
		s.copy.clear(msg)
	}
	return s, nil
}

// collect gathers BOTH listings asynchronously; the round rides back
// as one storageDataMsg. One command per round keeps the two views in
// lockstep — toggling `d` re-renders the other half of the same
// snapshot instead of collecting it on demand.
func (s *storage) collect() tea.Cmd {
	return func() tea.Msg {
		msg := storageDataMsg{}
		msg.filesystems, msg.fsErr = s.lister.Filesystems()
		msg.disks, msg.diskErr = s.lister.Disks()
		return msg
	}
}

// UpdateKey applies the screen's keymap, which shadows the global
// one per key (ARCHITECTURE.md §6: q quits, ? helps, tab cycles —
// those still fall through; sort, filter and view keys are claimed
// here). Filter mode is exclusive: while open it consumes every key.
// The view toggle and the filter key are shared by both views; the
// sort bindings belong to their view — use/mount/size order
// filesystems, name orders disks — so a keypress means what the
// visible table says it means.
func (s *storage) UpdateKey(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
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
	case key.Matches(msg, s.keys.ToggleView):
		s.toggleView()
		return s, nil, true
	case key.Matches(msg, s.keys.Copy):
		return s, s.copySelected(), true
	case key.Matches(msg, s.keys.Filter):
		s.filtering = true
		s.filter.Focus()
		return s, nil, true
	}

	// esc first clears an applied filter; a second esc then falls through
	// to the shell (which pops a pushed detail, or does nothing at the
	// module level). Closing the input itself keeps the filter applied,
	// so clearing is an explicit second step instead of a silent loss.
	if msg.String() == "esc" && strings.TrimSpace(s.filter.Value()) != "" {
		s.filter.SetValue("")
		s.reapply()
		return s, nil, true
	}

	if s.view == storageDisks {
		switch {
		case key.Matches(msg, s.keys.SortName):
			s.diskDesc = !s.diskDesc
			s.reapply()
		default:
			return s.claimNav(msg)
		}
		return s, nil, true
	}

	switch {
	case key.Matches(msg, s.keys.SortMount):
		s.applyFsSort(fsSortMount)
	case key.Matches(msg, s.keys.SortUse):
		s.applyFsSort(fsSortUse)
	case key.Matches(msg, s.keys.SortSize):
		s.applyFsSort(fsSortSize)
	default:
		return s.claimNav(msg)
	}
	return s, nil, true
}

// copySelected writes the cursor's row of the active view to the injected
// clipboard as one tab-separated line of full values and arms the transient
// note. An empty listing is a no-op.
func (s *storage) copySelected() tea.Cmd {
	if s.view == storageDisks {
		idx, ok := selectedIndex(s.table.Cursor(), len(s.diskView))
		if !ok {
			return nil
		}
		if s.copier != nil {
			s.copier(diskCopyText(s.diskView[idx]))
		}
		return s.copy.arm()
	}
	idx, ok := selectedIndex(s.table.Cursor(), len(s.fsView))
	if !ok {
		return nil
	}
	if s.copier != nil {
		s.copier(fsCopyText(s.fsView[idx]))
	}
	return s.copy.arm()
}

// fsCopyText renders one filesystem row as plain text in the table's column
// order, keeping device, mount and type whole instead of clipped.
func fsCopyText(part core.Partition) string {
	return strings.Join([]string{
		part.Device,
		part.Mount,
		part.FSType,
		format.Bytes(part.Total),
		format.Bytes(part.Used),
		format.Bytes(part.Avail),
		usePctCell(part.UsedPct),
	}, "\t")
}

// diskCopyText renders one disk row as plain text in the table's column
// order, with the same display formats the cells use.
func diskCopyText(disk core.Disk) string {
	return strings.Join([]string{
		disk.Name,
		disk.Model,
		format.Bytes(disk.SizeBytes),
		strconv.Itoa(len(disk.Partitions)),
		strconv.FormatUint(disk.Reads, 10),
		strconv.FormatUint(disk.Writes, 10),
	}, "\t")
}

// claimNav offers the key to the table's navigation bindings only;
// every other key falls through to the global keymap (the §6
// per-key shadowing rule, not wholesale).
func (s *storage) claimNav(msg tea.KeyMsg) (Screen, tea.Cmd, bool) {
	km := s.table.KeyMap
	if !key.Matches(msg, km.LineUp, km.LineDown, km.PageUp, km.PageDown,
		km.HalfPageUp, km.HalfPageDown, km.GotoTop, km.GotoBottom) {
		return s, nil, false
	}
	var cmd tea.Cmd
	s.table, cmd = s.table.Update(msg)
	return s, cmd, true
}

// UpdateMouse handles the wheel and left clicks on the table. The wheel
// moves the selection by tableWheelStep rows, clamped at both ends — the
// exact navigation the arrow keys offer — and a left press selects the
// clicked row, the same parity. Events over the sidebar or header carry
// negative coordinates and fall through to the shell.
func (s *storage) UpdateMouse(msg tea.MouseMsg) (Screen, tea.Cmd, bool) {
	event := tea.MouseEvent(msg)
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
		// The table owns the header (row 0) plus its viewport rows; the
		// filter and status lines below it keep their own rows, so a
		// wheel there falls through.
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
	s.scrollRows(row - s.table.Cursor())
	return s, nil, true
}

// scrollRows moves the table selection by delta rows; the widget clamps
// at both ends.
func (s *storage) scrollRows(delta int) {
	if delta < 0 {
		s.table.MoveUp(-delta)
		return
	}
	s.table.MoveDown(delta)
}

// toggleView swaps the rendered half of the last round: `d` between
// FILESYSTEMS and DISKS. The two views carry different column sets,
// and bubbles' UpdateViewport renders the rows it holds against the
// columns it holds — a row with more cells than the active column
// set panics on the extra cell — so the rows clear before the column
// swap and reapply() rebuilds them for the new view. The cursor lands
// at the top: the two views list different entities, so there is no
// row identity to preserve across the swap.
func (s *storage) toggleView() {
	if s.view == storageDisks {
		s.view = storageFilesystems
	} else {
		s.view = storageDisks
	}
	s.table.SetRows(nil)                          // old-shaped rows must not meet the new columns
	s.table.SetColumns(s.columnsFor(s.lastWidth)) // safe on an empty table
	s.reapply()                                   // rows for the new view, cursor to the top
}

// applyFsSort switches the filesystems sort column, flipping the
// direction when the same key repeats. Use% starts descending — the
// attention direction; mount and size start ascending.
func (s *storage) applyFsSort(k fsSortKey) {
	if s.fsSort == k {
		s.fsDesc = !s.fsDesc
	} else {
		s.fsSort = k
		s.fsDesc = k == fsSortUse
	}
	s.reapply()
}

// reapply re-derives the displayed rows of the ACTIVE view from the
// last round, the filter and the sort, keeping the cursor on the same
// row identity when possible: the mount point in the filesystems
// view, the disk name in the disks view.
func (s *storage) reapply() {
	if s.view == storageDisks {
		name := ""
		// The cursor can sit outside the view (an empty table parks
		// bubbles' cursor at -1), so bounds-check before reading the
		// identity row.
		if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.diskView) {
			name = s.diskView[cursor].Name
		}
		s.diskView = s.filterAndSortDisks()
		s.table.SetRows(s.rowsFor(s.lastWidth))
		if idx := indexOfDisk(s.diskView, name); idx >= 0 {
			s.table.SetCursor(idx)
		} else {
			s.table.SetCursor(0)
		}
		anchorTableCursor(&s.table)
		return
	}

	mount := ""
	if cursor := s.table.Cursor(); cursor >= 0 && cursor < len(s.fsView) {
		mount = s.fsView[cursor].Mount
	}
	s.fsView = s.filterAndSortFilesystems()
	s.table.SetRows(s.rowsFor(s.lastWidth))
	if idx := indexOfMount(s.fsView, mount); idx >= 0 {
		s.table.SetCursor(idx)
	} else {
		s.table.SetCursor(0)
	}
	anchorTableCursor(&s.table)
}

// filterAndSortFilesystems narrows the collected listing to rows whose
// device, mount point or fstype contains the filter query
// (case-insensitive substring), then sorts the survivors by the
// active column: UsedPct, mount path or total size, with the mount
// path as the alphabetical tie-break.
func (s *storage) filterAndSortFilesystems() []core.Partition {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.Partition, 0, len(s.filesystems))
	for _, part := range s.filesystems {
		if query != "" &&
			!strings.Contains(strings.ToLower(part.Device), query) &&
			!strings.Contains(strings.ToLower(part.Mount), query) &&
			!strings.Contains(strings.ToLower(part.FSType), query) {
			continue
		}
		out = append(out, part)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		less := func() bool {
			switch s.fsSort {
			case fsSortMount:
				return a.Mount < b.Mount
			case fsSortSize:
				if a.Total != b.Total {
					return a.Total < b.Total
				}
				return a.Mount < b.Mount
			default: // fsSortUse
				if a.UsedPct != b.UsedPct {
					return a.UsedPct < b.UsedPct
				}
				return a.Mount < b.Mount
			}
		}()
		if s.fsDesc {
			return !less && !equalFsRow(a, b, s.fsSort)
		}
		return less
	})
	return out
}

// filterAndSortDisks narrows the collected listing to rows whose name
// or model contains the filter query, then sorts by name; the single
// sort column has no tie-break beyond the stable listing order.
func (s *storage) filterAndSortDisks() []core.Disk {
	query := strings.ToLower(strings.TrimSpace(s.filter.Value()))
	out := make([]core.Disk, 0, len(s.disks))
	for _, disk := range s.disks {
		if query != "" &&
			!strings.Contains(strings.ToLower(disk.Name), query) &&
			!strings.Contains(strings.ToLower(disk.Model), query) {
			continue
		}
		out = append(out, disk)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if s.diskDesc {
			return !strings.EqualFold(a.Name, b.Name) &&
				strings.ToLower(a.Name) > strings.ToLower(b.Name)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

// equalFsRow reports whether two filesystem rows tie on the active
// sort column; stable order keeps the listing order for ties.
func equalFsRow(a, b core.Partition, k fsSortKey) bool {
	if !strings.EqualFold(a.Mount, b.Mount) {
		return false
	}
	switch k {
	case fsSortSize:
		return a.Total == b.Total
	case fsSortUse:
		return a.UsedPct == b.UsedPct
	default:
		return true
	}
}

func indexOfMount(parts []core.Partition, mount string) int {
	for i, part := range parts {
		if part.Mount == mount {
			return i
		}
	}
	return -1
}

func indexOfDisk(disks []core.Disk, name string) int {
	for i, disk := range disks {
		if disk.Name == name {
			return i
		}
	}
	return -1
}

// usePctColor maps a usage percentage to its theme color with the
// same policy as the dashboard's bars (renderBar, dashboard.go):
// Danger at 90% and above, Warning from 70%, Success below — one
// usage-color language across screens. The thresholds once diverged
// (Secondary from 75%) and a brand tone is not a health signal.
func usePctColor(pct float64, th theme.Theme) lipgloss.Color {
	switch {
	case pct >= 90:
		return th.Danger
	case pct >= 70:
		return th.Warning
	default:
		return th.Success
	}
}

// usePctCell renders one USE% cell as PLAIN text: df's integer display —
// the raw percentage rounded UP to the next integer (coreutils df.c), 0
// staying 0. It must stay plain: bubbles/table v1.0.0 truncates every
// cell with runewidth.Truncate, which counts escape runes as display
// width, so a pre-styled value is cut mid-sequence and the unterminated
// CSI corrupts the following line. paintUsePct adds the threshold color
// to the rendered table instead.
func usePctCell(pct float64) string {
	value := int(math.Ceil(pct))
	return fmt.Sprintf("%d%%", value)
}

// rightCell pads value to width display cells on the left so numeric
// columns align on their digits; values wider than the column are
// clipped and keep their leftmost characters. It is used only for plain
// cell values (see usePctCell for why styled values must not reach the
// table widget).
func rightCell(value string, width int) string {
	value = clip(value, width)
	if pad := width - lipgloss.Width(value); pad > 0 {
		return strings.Repeat(" ", pad) + value
	}
	return value
}

// paintUsePct colorizes the USE% values of a rendered filesystems
// table. Color is picked from the displayed integer — the same
// rounded-up value the user reads — so a row showing 70% never renders
// in the success tone. See paintLastColumn for why the cells stay
// plain and the color arrives after the widget renders.
func paintUsePct(rendered string, cols []table.Column, th theme.Theme) string {
	return paintLastColumn(rendered, cols, func(label string) (lipgloss.Color, bool) {
		pct, ok := parseUsePct(label)
		if !ok {
			return "", false
		}
		return usePctColor(pct, th), true
	})
}

// parseUsePct reads a rendered USE% label back into its displayed
// percentage ("66%" -> 66).
func parseUsePct(label string) (float64, bool) {
	number, ok := strings.CutSuffix(label, "%")
	if !ok {
		return 0, false
	}
	value, err := strconv.Atoi(number)
	if err != nil {
		return 0, false
	}
	return float64(value), true
}

// fsRowsFor renders the displayed filesystems as table rows clipped
// to their column widths so alignment never breaks on long mount
// points (the file systems view renders df's SIZE/USED/AVAIL as
// format.Bytes and USE% as df's rounded-up integer). Values stay plain;
// View colorizes USE% after the widget renders (paintUsePct).
func fsRowsFor(parts []core.Partition, width int) []table.Row {
	cols := fsColumnsFor(width)
	rows := make([]table.Row, 0, len(parts))
	for _, part := range parts {
		rows = append(rows, table.Row{
			clip(part.Device, cols[0].Width),
			clip(part.Mount, cols[1].Width),
			clip(part.FSType, cols[2].Width),
			rightCell(format.Bytes(part.Total), cols[3].Width),
			rightCell(format.Bytes(part.Used), cols[4].Width),
			rightCell(format.Bytes(part.Avail), cols[5].Width),
			rightCell(usePctCell(part.UsedPct), cols[6].Width),
		})
	}
	return rows
}

// diskRowsFor renders the displayed disks as table rows, clipped, with
// the numeric columns right-aligned.
func diskRowsFor(disks []core.Disk, width int) []table.Row {
	cols := diskColumnsFor(width)
	rows := make([]table.Row, 0, len(disks))
	for _, disk := range disks {
		rows = append(rows, table.Row{
			clip(disk.Name, cols[0].Width),
			clip(disk.Model, cols[1].Width),
			rightCell(format.Bytes(disk.SizeBytes), cols[2].Width),
			rightCell(strconv.Itoa(len(disk.Partitions)), cols[3].Width),
			rightCell(strconv.FormatUint(disk.Reads, 10), cols[4].Width),
			rightCell(strconv.FormatUint(disk.Writes, 10), cols[5].Width),
		})
	}
	return rows
}

// Title implements Screen.
func (s *storage) Title() string { return "Storage" }

// Hints implements Screen: the storage keymap as the help overlay
// shows it below the global section.
func (s *storage) Hints() []key.Binding {
	return s.keys.hints()
}

// View renders the active table with a filter line and a status line.
func (s *storage) View(width, height int) string {
	if width != s.lastWidth {
		s.lastWidth = width
		s.table.SetColumns(s.columnsFor(width))
		s.table.SetWidth(width)
		// Column widths changed: the rows must be reclipped.
		s.table.SetRows(s.rowsFor(s.lastWidth))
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
	loaded, rowCount := s.fsLoaded, len(s.fsView)
	if s.view == storageDisks {
		loaded, rowCount = s.disksLoaded, len(s.diskView)
	}
	if loaded && rowCount == 0 && body > 1 {
		tableView = emptyTableView(tableView, body, s.emptyMessage(), width, muted)
	}
	if s.view == storageFilesystems {
		tableView = paintUsePct(tableView, s.columnsFor(width), s.theme)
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

// emptyMessage names why the active view is empty: no round listed
// anything, or the active filter kept none.
func (s *storage) emptyMessage() string {
	query := strings.TrimSpace(s.filter.Value())
	if s.view == storageDisks {
		if query != "" {
			return fmt.Sprintf("no disks match %q", query)
		}
		return "no disks collected"
	}
	if query != "" {
		return fmt.Sprintf("no filesystems match %q", query)
	}
	return "no filesystems collected"
}

// rowsFor renders the active view's rows.
func (s *storage) rowsFor(width int) []table.Row {
	if s.view == storageDisks {
		return diskRowsFor(s.diskView, width)
	}
	return fsRowsFor(s.fsView, width)
}

// statusLine composes the one-line footer: the ACTIVE view's
// collection error first — with the muted age of that half's listing
// still on screen while it stays (§5's keeps-last-good state) — its
// muted collecting state until the first round lands, else the view's
// listing summary with sort direction and the active filter.
func (s *storage) statusLine(muted, danger lipgloss.Style) string {
	if s.view == storageDisks {
		if s.diskErr != nil {
			return appendCopyNote(errStatus(s.diskErr, s.disksLastGood, muted, danger), s.copy.status, muted)
		}
		if !s.disksLoaded {
			return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
		}
		parts := []string{
			muted.Render(fmt.Sprintf("%d disks · sort name %s", len(s.diskView), sortArrow(s.diskDesc))),
		}
		if q := strings.TrimSpace(s.filter.Value()); q != "" {
			parts = append(parts, muted.Render(fmt.Sprintf("filter %q", q)))
		}
		return appendCopyNote(strings.Join(parts, " · "), s.copy.status, muted)
	}

	if s.fsErr != nil {
		return appendCopyNote(errStatus(s.fsErr, s.fsLastGood, muted, danger), s.copy.status, muted)
	}
	if !s.fsLoaded {
		return appendCopyNote(loadingStatus(muted), s.copy.status, muted)
	}
	parts := []string{
		muted.Render(fmt.Sprintf("%d filesystems · sort %s %s", len(s.fsView), s.fsSort, sortArrow(s.fsDesc))),
	}
	if q := strings.TrimSpace(s.filter.Value()); q != "" {
		parts = append(parts, muted.Render(fmt.Sprintf("filter %q", q)))
	}
	return appendCopyNote(strings.Join(parts, " · "), s.copy.status, muted)
}

// FocusAttention lands the Storage screen on the filesystems behind a
// dashboard attention row (ARCHITECTURE.md §3/§6): the filesystems view
// comes back, Use% sorts descending, the filter clears and the fullest
// mount is selected.
func (s *storage) FocusAttention(kind AttentionKind) {
	if kind != AttentionFilesystems {
		return
	}
	s.filtering = false
	s.filter.Blur()
	s.filter.SetValue("")
	s.view = storageFilesystems
	s.fsSort = fsSortUse
	s.fsDesc = true
	s.table.SetRows(nil)                          // old-shaped rows must not meet the new columns
	s.table.SetColumns(s.columnsFor(s.lastWidth)) // safe on an empty table
	s.reapply()
	s.table.SetCursor(0)
	anchorTableCursor(&s.table)
}

var _ AttentionFocuser = (*storage)(nil)
