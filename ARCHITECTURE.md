# serverctl Architecture

**serverctl is a local-first, single-binary TUI for monitoring and administering Linux servers over SSH, built in Go with Bubble Tea.** It runs unprivileged and read-only by default, prefers kernel interfaces (`/proc`, `/sys`, D-Bus) over shelling out, and gates every mutating operation behind a whitelist and a confirmation prompt. First target platform: Arch Linux.

## 1. Overview

serverctl answers two questions in one terminal process: *what is this server doing right now*, and *what may I safely change*. A dashboard-first shell organizes monitoring modules behind a sidebar; all collection is asynchronous, and every screen is fully operable by keyboard or mouse over a plain SSH session.

Design principles:

| Principle | Commitment |
|-----------|------------|
| Local-first single binary | One self-contained executable; no daemon, no database, no runtime dependencies. |
| Low resource usage | Bounded goroutines, configurable refresh intervals, no hidden background polling. |
| Security-first, minimal privilege | Read-only and unprivileged by default; privileged work only via D-Bus/PolicyKit. |
| No arbitrary shell execution | Whitelisted fixed-argv commands only; never `sh -c` with user input. |
| Keyboard/mouse parity | Every mouse action has a keyboard equivalent; the keymap is configurable. |
| Modular and extensible | Modules register behind interfaces; adding one never touches the UI shell. |

## 2. Layered architecture

Dependencies point downward only: `ui` consumes ports defined in `core`; `collectors` and `actions` implement them. The UI never touches `/proc` directly, collectors never mutate, and `actions` is the **only** layer allowed to change system state.

```
┌────────────────────────────────────────────────────────┐
│ cmd/serverctl        entrypoint · flag/config wiring   │
├────────────────────────────────────────────────────────┤
│ internal/ui          root model · router · components  │
├────────────────────────────────────────────────────────┤
│ internal/config      YAML: theme · keymap · interval   │
├────────────────────────────────────────────────────────┤
│ internal/core        domain models · registry · ports  │
├──────────────────────────────┬─────────────────────────┤
│ internal/collectors          │ read-only adapters      │
│ internal/actions             │ whitelisted mutations   │
├──────────────────────────────┴─────────────────────────┤
│ Linux: /proc · /sys · D-Bus · journal · wtmp · pacman  │
└────────────────────────────────────────────────────────┘
```

| Layer | Responsibility | Package |
|-------|----------------|---------|
| Entrypoint | CLI flags, config load, process wiring | `cmd/serverctl` |
| Config | YAML config: theme preset (dark/light/dracula/nord/gruvbox/catppuccin/solarized/tokyo-night/high-contrast), keybindings, refresh interval | `internal/config` |
| Core | Domain models, module registry, collector/action interfaces (ports) | `internal/core` |
| Collectors | Read-only adapters: procfs (`/proc`), sysfs/hwmon (`/sys`), systemd via D-Bus (`go-systemd`), journal (`sdjournal`), pacman local database (package count), login records (`/var/log/wtmp`, `lastlog`), Docker-compatible Engine API over the local unix socket (containers) | `internal/collectors` |
| Actions | **Only layer allowed to mutate**: whitelisted service start/stop/restart via D-Bus and process signals, each gated by confirmation | `internal/actions` |
| Demo | Deterministic fixtures for `--demo`; implements the screen read ports with curated data and simulates every action without system or audit access | `internal/demo` |
| UI | Bubble Tea root model, screen router, sidebar, reusable components (table, modal, palette, help overlay), themes (color presets and the mono NO_COLOR palette), keymap | `internal/ui` |

## 3. Modules

| Module | Data source | Refresh cadence |
|--------|-------------|-----------------|
| Dashboard / overview | Aggregated CPU, memory, load, uptime, kernel, hardware | 2 s default (config `refresh_seconds`) |
| Attention panel (dashboard) | Failed `.service` units (`ListUnits` only), filesystems, failed SSH attempts; load and core count from the dashboard snapshot | 30 s default (config `intervals.attention`) |
| Processes | `/proc/<pid>/` | 2 s default (config `refresh_seconds`) |
| Services | systemd D-Bus API (`ListUnits` every round; `ListUnitFiles` cached for 5 min) | 5 s default (config `intervals.services`) |
| Logs | journal via `sdjournal` | follow, 1 s default (config `intervals.logs`) |
| Storage | `/proc/mounts`, `statfs`, `/proc/diskstats` | 30 s default (config `intervals.storage`) |
| Network | `/proc/net/dev`, sysfs | 2 s default (config `intervals.network.interfaces`) |
| Ports / connections | `/proc/net/{tcp,tcp6,udp,udp6,unix}` | 5 s default (config `intervals.network.sockets`) |
| Packages | pacman local database (installed count; other distros post-MVP) | 30 s self-tick (config `intervals.packages`) |
| Users / sessions | logind D-Bus (utmp file fallback) | 10 s default (config `intervals.users.sessions`) |
| SSH audit | journal of the sshd process family (auth log, wtmp fallbacks) | 30 s default (config `intervals.users.attempts`) |
| Containers | Docker-compatible Engine API over a local unix socket; rootless Podman/Docker sockets before system-wide ones | 10 s default (config `intervals.containers`) |
| Sensors | `/sys/class/hwmon` | each dashboard round (`refresh_seconds`) |
| System info | `/proc/cpuinfo`, `uname`, DMI sysfs | each dashboard round (`refresh_seconds`) |

Dashboard and Processes ride the shell-wide `refresh_seconds` ticker; every other chain is self-ticked with its own default, and the config file's `intervals` section overrides any of them (per-key merge in seconds, minimum 1). Services refreshes live state with `ListUnits` on every round and caches the expensive `ListUnitFiles` enablement metadata for five minutes (single-flight, last-good on failure); the attention panel reads only `ListUnits`, because failed units are always loaded and the panel must not pay the file-listing cost. The attention panel is the dashboard's own slow chain: units, filesystems and SSH attempts refresh on `intervals.attention` (30 s default) and the chain dies when the dashboard is left, while the load row reads the live 2 s snapshot instead of waiting for the slow round.

Sensors arrive pre-ordered by dashboard usefulness (CPU headline temps first, unknown chips last); the Sensors collector owns the ordering, and the Dashboard renders its slice unmodified.

`--demo` swaps the live source bundle for `internal/demo`: the same screen ports, backed by curated fixtures and a fixed clock. The demo source never reads `/proc`, `/sys`, D-Bus, the journal or a local socket; its signal adapter simulates success, its unit adapter simulates success and records the resulting unit state so the listings and the attention panel agree, clipboard copies go to a no-op sink, and both the app gate and the screen-owned modal records use a no-op audit sink. The live path remains `collectors.System` plus `actions.Actor`.

## 4. Data models

```go
type ServerSnapshot struct {
    Hostname string
    Kernel   KernelInfo
    CPU      CPUInfo
    Memory   MemoryInfo
    Load     LoadAvg
    Uptime   time.Duration
    At       time.Time
}

type KernelInfo struct{ Release, Version, Arch, HardwareModel string }
type LoadAvg    struct{ Load1, Load5, Load15 float64 }
type CPUInfo struct {
    Model  string
    Cores  int
    Usage  float64   // aggregate percent
    PerCPU []float64
    Measured bool    // false on the first round, before a baseline sample
}
type MemoryInfo struct {
    Total, Used, Available uint64
    SwapTotal, SwapUsed    uint64
}
type Process struct {
    PID, PPID int
    User      string
    Name      string
    State     string
    CPUPct    float64
    RSSBytes  uint64
    StartedAt time.Time
    Cmdline   string
}
type Service struct { // systemd unit
    Name, Description string
    Load, Active, Sub string
}
type JournalEntry struct {
    Time     time.Time
    Unit     string
    Priority int
    Message  string
}
type Partition struct {
    Device, Mount, FSType string
    Total, Used           uint64
}
type Disk struct {
    Name, Model string
    SizeBytes   uint64
    Partitions  []Partition
}
type NetworkInterface struct {
    Name, MAC string
    Addrs     []string
    Rx, Tx    uint64
    Up        bool
}
type ListenPort struct {
    Proto, Addr string
    Port        uint16
    PID         int
    Process     string
}
type PackageCount struct { // M6/M10: installed count only; per-package
    Distro    string         // listings remain post-MVP, pending updates
    Manager   string         // are out of scope — they need elevated
    Installed int            // tooling the unprivileged path avoids
}
type UserSession struct {
    User, TTY, From string
    LoginAt         time.Time
}
type SSHAttempt struct {
    Time     time.Time
    User     string
    SourceIP string
    Success  bool
}
type Container struct { // M11: read-only listing; uptime is display-derived
    ID      string        // full daemon ID; the screen shows the short form
    Name    string        // primary name, leading "/" stripped
    Image   string
    State   string        // running, exited, paused, created, restarting, dead
    Created time.Time
}
type ContainerList struct {
    Runtime    string // "docker" or "podman" — provenance from the socket
    Containers []Container
}
```

## 5. Event & update system

- The whole UI is one Bubble Tea root model; everything asynchronous arrives as a typed `tea.Msg`.
- Each module collects via a `tea.Cmd` with a per-module ticker (configurable interval); collection is async and cancellable on screen switch or quit — the UI never blocks on I/O.
- Results arrive as typed messages (e.g., `ProcessesUpdatedMsg`, `ActionResultMsg`) routed by the root model to the owning screen.
- Panels render explicit loading, error and stale states: the muted loading state covers a first round, the CPU panel says `measuring…` until its second sample supplies a baseline, and a failed round keeps the last good data on screen while the panel's status note carries the round error plus the age of that data (`stale 45s`), clearing both on the next good round; a failed collection degrades one panel, never the program.
- The dashboard attention chain applies the same rules per source: a failed units, filesystems or SSH round keeps that source's last good rows under its error and stale age while the other categories keep rendering; a good source moves to the new round. The load row is derived from the live snapshot, so a slow source never freezes it.
- Services splits live state from file metadata: `ListUnits` runs on every 5 s round; `ListUnitFiles` is cached for five minutes, concurrent rounds share one refresh, and a failed refresh keeps the last good enablement listing for another TTL. The attention panel reads loaded units only, so it never pays the file-listing cost.

## 6. Navigation & input

- Sidebar switches modules; screens form a stack (e.g., logs → filtered unit view), `esc` pops back.
- The header shows `serverctl › <screen>` on the left and `user@host` right-aligned. The identity comes from `$USER` (passwd fallback) and the collector hostname; a missing part degrades to the other, and the identity is dropped whole before the screen title is clipped, so the bar never exceeds the terminal width.
- The shell owns the stack of pushed screens: input and rendering go to the top entry while the sidebar selection stays on the base module. A module switch clears the stack; `esc` pops one entry and re-inits the module when the stack empties.
- Pushed details wrap their lines to the pane width and scroll: arrows move one row, `pgup`/`pgdn` a page, `ctrl+u`/`ctrl+d` half a page, `home`/`end` the ends, the wheel one row per notch, and `y` copies the detail text. Content that fits renders unchanged; a taller body trades the last row for a plain status naming the visible range. The journal entry detail preserves the message's physical lines, aligned under the value column, while the log list row stays single-line.
- Global keymap (quit, palette, help, sidebar focus) is shadowed by the active screen's keymap (sort, filter, signal).
- Command palette jumps to any module by fuzzy name (keyboard-only, like the help overlay) and lists context process actions (TERM, KILL, HUP) for the selected process; the shell owns a root confirmation for those actions and the action layer audits every signal outcome. It also lists Start/Stop/Restart for the selected unit: start is direct (not destructive), while stop and restart use the same root confirmation, and the action layer audits the outcome. The palette also lists the built-in theme presets: selecting one restyles the shell and every live screen in place and is session-local, never writing the config file. The help overlay lists every binding active in the current context.
- Mouse: cell-motion events hit-tested against registered zones (sidebar items, table rows, log lines, buttons). A left click on a sidebar entry switches modules and the wheel over the sidebar cycles them like `tab`/`shift+tab`; table screens scroll their selection one row per wheel notch, the same step the arrow keys take.
- Dashboard attention panel: while it has an actionable row, it shadows the global up/down/select bindings — `↑/↓` (or `k`/`j`, and any `keys` override) select; `enter` jumps to the owning module, Services for failed units, Storage for filesystems, Users for failed SSH attempts, clearing the screen stack and focusing the target's attention data; a left click selects the clicked row and the wheel moves one row per notch. The informational load row is not selectable, and with no actionable row every key and event falls through, so a healthy dashboard keeps the sidebar's old keyboard and mouse behavior.
- Clipboard copy uses OSC52 through `termenv`: a detail copies its title and body, Logs copies the selected plain entry line, and every table screen copies its selected row as one tab-separated line in column order, taken from the model at full fidelity so pane clipping never truncates the payload. The detail key is built-in like its scroll keys; the Logs and table copy actions are configurable through `screen_keys`. The copier is injected: tests capture the payload and demo mode uses a no-op sink, so neither touches a real clipboard. OSC52 is terminal-dependent: tmux needs clipboard passthrough (`set-clipboard on`), and the transient `copied` note means the sequence was emitted, not that the terminal accepted it. The opt-in `clipboard_fallback` config key prefers a local tool (`auto`, `wl-copy`, `xclip` or `xsel`) before OSC52: the shell resolves the binaries from `PATH` once, pipes the text on stdin (never argv or a shell), discards their output and bounds the attempt with a short timeout; `auto` tries every tool found in order until one succeeds, and when all are missing or fail the copy falls through to OSC52. The fallback runs on the machine hosting serverctl, so it does not repair OSC52 over SSH to a headless server, and it is documented as a trust decision: a compromised `PATH` executes code with the user's privileges, X11 clipboard contents are readable by other local clients, and clipboard managers may persist them.
- Parity rule: **every mouse action has a keyboard equivalent**; all bindings are configurable via the config file.
- Screen-local action bindings are configurable per screen through the `screen_keys` section, e.g. `screen_keys: {processes: {kill: K}}`; unknown screen or action names fail before the TUI starts, and absent actions keep the screen's built-in defaults. Configurable screens and actions: processes (enter, term, kill, sort_cpu, sort_mem, sort_pid, sort_name, filter, copy), services (enter, filter, start, stop, restart, sort_name, sort_active, copy), logs (filter, follow, enter, copy), storage (toggle_view, filter, sort_use, sort_mount, sort_size, sort_name, copy), network (cycle_view, filter, sort_name, sort_rx, sort_tx, sort_port, sort_state, sort_local, copy), users (cycle_view, copy), containers (filter, sort_name, sort_state, sort_image, sort_uptime, clear_filter, copy).
- Table and viewport navigation keys (arrows, pgup/pgdown, home/end, half-page) are built-in and NOT configurable through `screen_keys` in this milestone; only the action names above can be rebound. The dashboard attention selection is driven by the global `keys.up`, `keys.down` and `keys.select` bindings, so global overrides apply there.

## 7. Security model

| Control | Mechanism |
|---------|-----------|
| Whitelist-only actions | Only operations registered in `internal/actions` may run; there is no generic command runner. |
| Confirmation gates | Destructive operations (service stop/restart, process signals) require an explicit modal confirmation. |
| No shell interpolation | External commands run via `exec` with fixed argv and timeouts; never `sh -c`; no user-typed arguments. |
| Unprivileged by default | All reads work as a regular user, and the tool is fully useful in read-only mode — with one qualification below: a system-wide Docker socket is root-equivalent by the daemon's own access model. |
| Privileged ops via D-Bus | systemd mutations go through the system bus and PolicyKit, not setuid or sudo wrappers. |
| Preflight advisories | Before a unit mutation, a read-only `CheckAuthorization` query tells the UI whether the action can run without an agent. When it cannot, the modal explains why and offers the exact `sudo systemctl` command to copy; the query never prompts, and the command is never executed. |
| Container socket read-only | The Containers module issues read-only GETs only, but access to a system-wide Docker socket grants the same power as the `docker` group — effectively root. Rootless Podman sockets are per-user and need no extra group. |
| Audit | Every action attempt (denied, confirmed, executed, failed) is logged locally. |

## 8. System information strategy

Prefer kernel interfaces over shelling out. When a command is unavoidable (the `pacman -Qq` fallback, rpm's `rpm -qa`), it runs with fixed argv, a timeout, and its output is parsed — never re-interpolated.

| Info area | Preferred source | Fallback |
|-----------|------------------|----------|
| CPU usage / model | `/proc/stat`, `/proc/cpuinfo` | — |
| Memory | `/proc/meminfo` | `sysinfo(2)` |
| Load / uptime | `/proc/loadavg`, `/proc/uptime` | — |
| Kernel | `uname(2)`, `/proc/version` | — |
| Hardware | sysfs/DMI (`/sys/devices/virtual/dmi`) | `/proc/cpuinfo` |
| Sensors | `/sys/class/hwmon` | — |
| Disks / partitions | `/proc/mounts`, `statfs`, `/proc/diskstats` | `lsblk -J` (fixed argv) |
| Network interfaces | `/proc/net/dev`, sysfs, netlink | `ip -j address` (fixed argv) |
| Ports / connections | `/proc/net/{tcp,tcp6,udp,udp6}` | `ss` (fixed argv) |
| Processes | `/proc/<pid>/` | — |
| Services | systemd D-Bus API (`ListUnits`; `ListUnitFiles` cached for 5 min) | — |
| Journal | `sdjournal` API | — |
| Installed package count (pacman) | pacman local database directory (`/var/lib/pacman/local`) | `pacman -Qq` (fixed argv, timeout) |
| Installed package count (dpkg) | dpkg package database (`/var/lib/dpkg/status`) | — |
| Installed package count (rpm) | `rpm -qa` (fixed argv, timeout; rpm has no text database) | — |
| Users / sessions | logind D-Bus | utmp file |
| SSH attempts | journal `SYSLOG_IDENTIFIER` of the sshd process family (covers `sshd.service`, `ssh.service` and socket-activated `sshd@N.service`) | `/var/log/auth.log` or `/var/log/secure`; then `/var/log/wtmp` (successful remote logins) |
| Containers | Docker-compatible Engine API over a local unix socket — unversioned `GET /containers/json?all=1`; rootless Podman/Docker sockets before system-wide ones | next candidate socket; aggregated per-path error when none answers; no exec |

## 9. Key dependencies

The dependency list is deliberately short; every entry must justify its place.

| Dependency | Rationale |
|------------|-----------|
| `charmbracelet/bubbletea` | Elm-style TUI runtime: messages, commands, mouse events. |
| `charmbracelet/bubbles` | Reusable components: table, text input, viewport. |
| `charmbracelet/lipgloss` | Styling and the built-in theme presets. |
| `coreos/go-systemd` (with `godbus/dbus`) | systemd units and journal via D-Bus without shelling out. |
| `gopkg.in/yaml.v3` | User configuration parsing. |

## 10. Testing strategy

- Parsers (`/proc`, `/sys`, pacman output) are tested with golden files under `testdata/`.
- The Services unit-file cache is tested with injected clocks and call counters: live `ListUnits` runs every round, `ListUnitFiles` only on TTL expiry, concurrent rounds share one refresh, and a failed refresh keeps the last good file state. The Network screen takes the same injected clock, so its rate window is exact and the suite is stable under `-race`.
- TUI flows are tested with `teatest`: drive messages in, assert the rendered view. The demo sources have unit tests for determinism and data shape, and the demo dashboard/processes renders are frozen as golden files through the real shell; demo action tests assert that no audit log is created.
- `internal/actions` sits behind interfaces so tests run against fakes — no test mutates a real system. CI runs build, vet, lint and `go test -race` on every pull request, publishes the coverage profile as a workflow artifact, and runs `govulncheck` weekly on a schedule rather than per pull request.

## 11. Non-goals (MVP)

- No database or persistence layer.
- No WebUI or remote API.
- No multi-server management.
- No historical metrics beyond live views.
