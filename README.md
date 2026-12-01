# serverctl

**Local-first, single-binary TUI for Linux server administration and monitoring over SSH.**

[![CI](https://github.com/felipecastillo-b/serverctl/actions/workflows/ci.yml/badge.svg)](https://github.com/felipecastillo-b/serverctl/actions/workflows/ci.yml)
[![Go 1.24+](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

## What is serverctl?

serverctl is a local-first, single-binary TUI for administering and monitoring Linux
servers over SSH. Every screen is fully operable by keyboard and mouse. It is
security-first by design: read-only by default with no privilege escalation, and
every mutating action whitelisted and gated behind a confirmation prompt.

## Status

> **v0.12.0 is released — milestones M0–M8 shipped in v0.1.0; v0.2.0 fixed
> sensor detection; v0.2.1 hardened the release pipeline and UI; v0.3.0 added
> portability; v0.4.0 added containers; v0.5.0 shipped SMART disk health and
> v0.5.1 removed it because SMART reads require root or `CAP_SYS_RAWIO`;
> v0.6.0 delivered UX depth: screen stack and detail views, root-confirmed
> palette actions with audit, full mouse parity, and configurable screen keys;
> v0.6.1 fixed table column separation; v0.7.0 improved dashboard readability:
> load normalized against cores, per-core CPU tables and heatmaps, aligned
> memory/swap rows, and grouped color-coded sensors; v0.8.0 improved the
> processes panel: a pane-wide aligned table, empty-filter states, sort
> changes landing on the top consumer, and one-row-per-notch mouse-wheel
> navigation; v0.9.0 improved the services panel: one-row-per-notch wheel
> navigation, a color-coded health summary, empty states, and sort changes
> landing on the first unit; v0.10.0 improved the logs panel: a shared
> keyboard/mouse selection cursor, one-row-per-notch wheel navigation,
> explicit follow pause/resume, paused-position and no-match status, and
> idle-round render caching; v0.11.0 fixed the storage panel: rows no longer
> overlay the sidebar, fast module switches leave no stale content, usage
> quantities are right-aligned and threshold-colored, empty views explain
> themselves, and the table and module sidebar scroll with the mouse wheel;
> v0.12.0 improved the network panel: a persistent Interfaces/Ports/Connections
> switcher with a marked active view, mouse-wheel navigation, per-view empty
> states, filter clearing, sort-to-top selection, and active-view-only
> re-rendering.**
> The binary launches the full TUI: dashboard, processes, services and journal
> logs, storage, network, packages, access audit, and containers, with a
> command palette, screen stack and detail views, keyboard and mouse control,
> per-screen keybindings, and dark/light themes.
> Grab it from the
> [releases page](https://github.com/felipecastillo-b/serverctl/releases) —
> [ROADMAP.md](ROADMAP.md) tracks what is next.

## Features

- Dashboard overview: CPU, memory, load, uptime, kernel, hardware summary
- Process list with sort/filter, mouse-wheel navigation, confirmed signal actions, and drill-down details
- systemd services (start/stop/restart via D-Bus) with mouse-wheel navigation, a journal log viewer with keyboard/mouse selection, and drill-down details
- Screen stack with detail views: process, unit and log-entry drill-down; `esc` pops
- Palette actions: process signals and unit lifecycle, root-confirmed and audited
- Per-screen action keybindings via the `screen_keys` config section
- Storage: disks, partitions and usage with sort/filter, threshold-colored usage, empty states, and mouse-wheel navigation
- Network: interfaces, live traffic, listening ports and active connections, with a view switcher, sort/filter, empty states, and mouse-wheel navigation
- Installed package count via pacman, dpkg or rpm
- Users and login sessions (logind D-Bus, utmp fallback)
- SSH login attempt audit (journal, auth log and wtmp fallbacks)
- Containers: Docker and Podman listings from the local socket, with state, image and uptime
- Hardware sensors via hwmon: grouped by chip, aligned, color-coded by temperature, and ordered by dashboard usefulness

## Requirements

- Linux. serverctl targets systemd-based distributions — the services and
  journal screens read systemd over D-Bus and sdjournal.
- Arch Linux is the verified platform today; the dpkg and rpm package-count
  adapters are fixture-tested.
- Containers are optional: the module reads a local Docker or Podman socket
  when one exists. No container daemon is required for the rest of the app.
- Go 1.24+ (plus the systemd headers) only if you build from source.

## Install

Two ways to get serverctl today, straight from GitHub:

**Prebuilt binary (recommended)** — download the tarball for your architecture
from the [releases page](https://github.com/felipecastillo-b/serverctl/releases)
(`serverctl_*_linux_amd64.tar.gz` or `serverctl_*_linux_arm64.tar.gz`), unpack
it, and put `serverctl` on your `PATH`.

**From source** — requires Go 1.24+ and the systemd headers (`systemd-libs` on
Arch, `libsystemd-dev` on Debian/Ubuntu), because the journal reader is cgo:

```bash
git clone https://github.com/felipecastillo-b/serverctl.git
cd serverctl
make build        # produces bin/serverctl
```

**Other distributions.** Arch Linux is the verified platform. The packages
screen adapts to the host's package manager: pacman's local database on Arch,
`/var/lib/dpkg/status` on Debian/Ubuntu, and `rpm -qa` on the Fedora/RHEL
family. Only Arch is exercised end to end today; the dpkg and rpm adapters are
fixture-tested.

## Usage

```bash
bin/serverctl                  # launch the TUI (q or ctrl+c quits, ? help, ctrl+p palette)
bin/serverctl -config FILE     # launch with a specific config file
bin/serverctl -version         # print the build version and exit
```

## Configuration

serverctl reads `$XDG_CONFIG_HOME/serverctl/config.yaml` (usually
`~/.config/serverctl/config.yaml`); `-config` overrides the location. A missing
file is fine: the built-in defaults apply. Invalid values fail before the TUI
starts.

```yaml
theme: dark              # dark | light
refresh_seconds: 2       # shell-wide cadence for Dashboard/Processes
intervals:               # per-chain self-tick cadences, in seconds
  services: 5
  logs: 1
  storage: 30
  network.interfaces: 2
  network.sockets: 5
  packages: 30
  users.sessions: 10
  users.attempts: 30
  containers: 10
keys:                    # global action -> key
  quit: q
  palette: ctrl+p
  help: "?"
  next_screen: tab
  prev_screen: shift+tab
  up: up
  down: down
  select: enter
  back: esc
screen_keys:             # screen -> action -> key
  processes:
    kill: K
    term: x
  services:
    stop: X
```

`keys` and `screen_keys` change only the actions you list; omitted actions keep
their built-in defaults. The configurable screen actions are listed in
[ARCHITECTURE.md](ARCHITECTURE.md) §6; table and viewport navigation keys are
built-in. Mutating actions also write the local audit trail at
`$XDG_STATE_HOME/serverctl/audit.log` (default
`~/.local/state/serverctl/audit.log`).

## Privileges

serverctl itself never escalates — no sudo, no setuid, no password prompts — and
every read it performs is read-only. The one privilege it can inherit rather
than grant is the container socket: reading a system-wide Docker socket carries
the same power as the `docker` group, which is effectively root. Rootless Podman
sockets belong to your user and need no extra group. Mutations ask systemd over
the system D-Bus, where PolicyKit decides whether the caller may run them.

- **Reads** work as a regular user and never write: the Containers module only
  issues GETs to the local daemon and never starts, stops, removes or execs
  anything. Journal entries are richer when your user is in the
  `systemd-journal` group, but nothing requires it.
- **Containers** are optional and prefer rootless: a Podman or rootless Docker
  socket needs no group membership, while a system-wide Docker socket is
  root-equivalent — joining the `docker` group is a real privilege grant, not a
  read convenience.
- **Mutations** (start/stop/restart) are polkit-gated, whitelisted, confirmed in
  a modal, and audited locally — there is no generic command runner.

From an active local session most distros let administrative users manage units
without a password. An SSH session is not "active local" to polkit, so managing
units over SSH typically fails with an interactive-authentication error —
serverctl deliberately ships no polkit authentication agent. Grant the right
explicitly instead, e.g. `/etc/polkit-1/rules.d/49-serverctl.rules`:

```javascript
// Allow members of the "serverctl" group to manage systemd units.
polkit.addRule(function (action, subject) {
    if (subject.isInGroup("serverctl") &&
        action.id == "org.freedesktop.systemd1.manage-units") {
        return polkit.Result.YES;
    }
});
```

Then add your user to the group: `usermod -aG serverctl $USER`.

## Project docs

| Document | Contents |
|----------|----------|
| [ARCHITECTURE.md](ARCHITECTURE.md) | Layers, modules, data sources, security model, testing strategy |
| [ROADMAP.md](ROADMAP.md) | Delivered milestones, release policy, known limitations and proposed roadmap |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Workflow, commit conventions, quality and security gates |

## Development

```bash
make build   # build bin/serverctl
make test    # run all tests
make lint    # run golangci-lint
make help    # list every target
```

## License

[MIT](LICENSE) © Felipe Castillo
