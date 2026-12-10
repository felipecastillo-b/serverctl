// Package screens defines the screen contract hosted by serverctl's UI
// shell and the registry of module screens that fill it.
package screens

import (
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/felipecastillo-b/serverctl/internal/actions"
	"github.com/felipecastillo-b/serverctl/internal/ui/theme"
)

// RefreshMsg is emitted by the app shell's ticker every configured interval
// and forwarded to the active screen; live screens re-collect their data on
// it (ARCHITECTURE.md §5). It lives in this package because app imports
// screens, and the message contract must not create an import cycle.
type RefreshMsg time.Time

// OpenDetailMsg asks the shell to push a static detail screen onto the
// navigation stack. Screens emit it as a command; the app owns the stack.
type OpenDetailMsg struct {
	Title string
	Lines []string
}

// AttentionKind names the dashboard attention category a jump targets
// (ARCHITECTURE.md §3/§6): failed units, full filesystems or failed SSH
// attempts. The load row has no kind because the dashboard owns it.
type AttentionKind string

const (
	AttentionFailedUnits AttentionKind = "failed-units"
	AttentionFilesystems AttentionKind = "filesystems"
	AttentionSSHAttempts AttentionKind = "ssh-attempts"
)

// JumpMsg asks the shell to activate a module after an attention row was
// selected. Attention is empty for a plain module jump; a screen that
// implements AttentionFocuser lands on the data behind the category.
type JumpMsg struct {
	ID        ID
	Attention AttentionKind
}

// AttentionFocuser lets the shell land a screen on the data that raised a
// dashboard attention row. Screens without it still receive the module
// jump.
type AttentionFocuser interface {
	FocusAttention(AttentionKind)
}

// NavKeys carries the resolved global navigation bindings the dashboard
// shares with its attention panel: the panel shadows up/down/select while
// it has an actionable row, so user overrides in `keys` keep working.
type NavKeys struct {
	Up     key.Binding
	Down   key.Binding
	Select key.Binding
}

// SignalTarget is the process a palette action can target.
type SignalTarget struct {
	PID  int
	Name string
}

// SignalTargeter lets the shell offer actions for the active screen's
// selected row. Screens without row actions do not implement it.
type SignalTargeter interface {
	SignalTarget() (SignalTarget, bool)
}

// ProcessSignalResultMsg reports a root-dispatched process signal outcome
// to the screen that owns the process listing.
type ProcessSignalResultMsg struct {
	PID       int
	Signal    actions.ProcessSignal
	Err       error
	Cancelled bool
}

// UnitAction is one of the three whitelisted unit lifecycle verbs.
type UnitAction string

const (
	UnitStart   UnitAction = "start"
	UnitStop    UnitAction = "stop"
	UnitRestart UnitAction = "restart"
)

// UnitTarget is the unit a palette action can target.
type UnitTarget struct {
	Name string
}

// UnitTargeter lets the shell offer lifecycle actions for the active
// screen's selected unit.
type UnitTargeter interface {
	UnitTarget() (UnitTarget, bool)
}

// UnitActionResultMsg reports a lifecycle outcome to the screen that owns
// the unit listing.
type UnitActionResultMsg struct {
	Action    UnitAction
	Unit      string
	Err       error
	Cancelled bool
}

// Cadences carries the refresh intervals of the nine self-ticked
// collection chains of ARCHITECTURE.md §3 from the config layer to
// the screen constructors. All() is the injection point: the app
// resolves the configured intervals into this struct so the screens
// package stays self-contained — it knows durations, never YAML
// keys. The shell-wide RefreshMsg screens (dashboard, processes) are
// not here: they ride the config's refresh_seconds, not intervals.
//
// A zero field means "use the built-in default for that chain", which
// the constructors apply, so a partially wired Cadences can never
// stall a screen on a zero tick.
type Cadences struct {
	Services          time.Duration
	Logs              time.Duration
	Storage           time.Duration
	Attention         time.Duration
	NetworkInterfaces time.Duration
	NetworkSockets    time.Duration
	Packages          time.Duration
	UsersSessions     time.Duration
	UsersAttempts     time.Duration
	Containers        time.Duration
}

// DefaultCadences returns the built-in per-chain intervals, the §3
// cadences the screens shipped with before they became configurable:
// one constant per chain.
func DefaultCadences() Cadences {
	return Cadences{
		Services:          defaultServicesInterval,
		Logs:              defaultLogsInterval,
		Storage:           defaultStorageInterval,
		Attention:         defaultAttentionInterval,
		NetworkInterfaces: defaultNetInterval,
		NetworkSockets:    defaultSocksInterval,
		Packages:          defaultPackagesInterval,
		UsersSessions:     defaultSessionsInterval,
		UsersAttempts:     defaultAttemptsInterval,
		Containers:        defaultContainersInterval,
	}
}

// SignalSender is the mutating surface a screen may call, satisfied by
// actions.Actor. Tests inject fakes so screen state machines can be
// exercised without touching real processes (ARCHITECTURE.md §4: actions
// is the only mutating layer).
type SignalSender interface {
	Signal(pid int, sig actions.ProcessSignal) error
}

// ID identifies a module screen. The declaration order matches the sidebar
// order of the modules listed in ARCHITECTURE.md §3.
type ID int

// The module screens of serverctl, in sidebar order.
const (
	Dashboard ID = iota
	Processes
	Services
	Logs
	Storage
	Network
	Packages
	Users
	Containers
)

// Screen is a module view hosted by the root model. The shell owns layout
// and styling; a screen renders plain content for the bounds it is given.
type Screen interface {
	// Init returns the screen's initial command; data collection is wired
	// by the real screens in M2.
	Init() tea.Cmd
	// Update handles a message routed by the root model and returns the
	// possibly updated screen.
	Update(tea.Msg) (Screen, tea.Cmd)
	// UpdateKey offers a keypress to the screen BEFORE the global keymap:
	// the active screen's keymap shadows the global one (ARCHITECTURE.md
	// §6). handled reports whether the screen consumed the key.
	UpdateKey(tea.KeyMsg) (Screen, tea.Cmd, bool)
	// UpdateMouse offers a mouse event to the screen BEFORE the shell's
	// sidebar hit-test; handled reports consumption. Coordinates are local
	// to the content pane the screen renders in: the shell subtracts the
	// sidebar width and the header row before delivery, so events over the
	// sidebar or header have negative coordinates and must be ignored. A
	// screen with an open modal must swallow every event.
	UpdateMouse(tea.MouseMsg) (Screen, tea.Cmd, bool)
	// View renders the screen within the given bounds in terminal cells.
	View(width, height int) string
	// Title is the short module name shown in the header and sidebar.
	Title() string
	// Hints lists the screen-specific keybindings rendered by the help
	// overlay below the global section.
	Hints() []key.Binding
}

// ThemeSetter lets the shell restyle a live screen in place after a
// runtime theme change. Screens store their palette for render-time
// styling and reinstall any construction-time styles — the tables —
// when the preset changes.
type ThemeSetter interface {
	SetTheme(theme.Theme)
}

// All returns one screen per module, in sidebar order, wired to the
// source bundle and the given cadences: the dashboard (system
// overview), processes, services (systemd units), logs (journal tail),
// storage (mounts and disks), network (interfaces and sockets),
// packages (installed count), users (login sessions and SSH attempts)
// and containers (local Docker/Podman daemon listing). The live app
// builds Sources from collectors.System and actions.Actor (see
// SourcesFromSystem); --demo builds it from internal/demo.
//
// All() is the intervals injection point of ARCHITECTURE.md §3: the
// app resolves the config's `intervals` section into cad, and each
// constructor receives its own chain's cadence (Network and Access
// receive both of theirs). screenKeys is the config's `screen_keys`
// section, passed to each screen that adopted overrides; absent screens
// keep their built-in bindings.
func All(th theme.Theme, src Sources, cad Cadences,
	screenKeys map[string]map[string]string, nav NavKeys) []Screen {
	out := make([]Screen, len(catalog))

	// Resolve the optional adapters once. A nil source is a wiring bug,
	// but the defaults keep a partially built Sources from panicking in
	// the live path.
	if src.Signal == nil {
		src.Signal = actions.Actor{}
	}
	if src.Units == nil {
		src.Units = actions.Actor{}
	}
	if src.Audit == nil {
		src.Audit = actions.Record
	}
	if src.Copy == nil {
		src.Copy = DefaultCopier
	}
	if src.Now == nil {
		src.Now = time.Now
	}

	for i, s := range catalog {
		switch s.id {
		case Dashboard:
			out[i] = newDashboard(src.Dashboard, th, cad.Attention, nav, src.Now)
		case Processes:
			processes := newProcesses(src.Processes, th, src.Signal, screenKeys["processes"])
			processes.setAudit(src.Audit)
			processes.now = src.Now
			out[i] = processes
		case Services:
			// src.Services is collectors.UnitCache in live mode: live
			// ListUnits state every round, ListUnitFiles metadata on a
			// slow TTL. src.Units is actions.Actor in live mode (m4a).
			services := newServices(src.Services, th, src.Units, cad.Services, screenKeys["services"])
			services.setAudit(src.Audit)
			services.setPreflight(UnitPreflight(src.Units))
			out[i] = services
		case Logs:
			// src.Journal is collectors.System over sdjournal (m4c).
			out[i] = newLogs(src.Journal, th, cad.Logs, screenKeys["logs"])
		case Storage:
			// src.Storage is collectors.System over /proc/mounts,
			// statfs and /proc/diskstats (m5a).
			out[i] = NewStorage(src.Storage, th, cad.Storage, screenKeys["storage"])
		case Network:
			// src.Net/src.Sockets are collectors.System over
			// /proc/net/dev + netlink and /proc/net/{tcp,tcp6,udp,udp6}
			// (m5b). Both chain intervals: interfaces and sockets.
			out[i] = NewNetwork(src.Net, src.Sockets, th, cad.NetworkInterfaces,
				cad.NetworkSockets, screenKeys["network"])
		case Packages:
			// src.Packages is collectors.System over the pacman local
			// database with a `pacman -Qq` fixed-argv fallback (m6a).
			out[i] = NewPackages(src.Packages, th, cad.Packages)
		case Users:
			// src.Sessions/src.Attempts are collectors.System over
			// logind D-Bus with a utmp fallback, and the sshd unit's
			// journal (m6b). Both chain intervals: sessions and attempts.
			out[i] = NewAccess(src.Sessions, src.Attempts, th, cad.UsersSessions,
				cad.UsersAttempts, screenKeys["users"])
		case Containers:
			// src.Containers is collectors.System over the local
			// Docker-compatible unix socket (m10b).
			containers := newContainers(src.Containers, th, cad.Containers, screenKeys["containers"])
			containers.now = src.Now
			out[i] = containers
		default:
			out[i] = s
		}
		installCopier(out[i], src.Copy)
	}
	return out
}

// installCopier hands the source bundle's clipboard writer to a screen
// that copies. Screens without a clipboard surface ignore it, so the loop
// in All stays uniform.
func installCopier(s Screen, copier Copier) {
	if setter, ok := s.(interface{ setCopier(Copier) }); ok {
		setter.setCopier(copier)
	}
}

// IDs returns the registered screen IDs in sidebar order, matching All().
func IDs() []ID {
	ids := make([]ID, len(catalog))
	for i, s := range catalog {
		ids[i] = s.id
	}
	return ids
}
