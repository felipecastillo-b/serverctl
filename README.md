# serverctl

**Single-host Linux server administration and monitoring in your terminal — over SSH, no browser, no daemon.**

[![CI](https://github.com/felipecastillo-b/serverctl/actions/workflows/ci.yml/badge.svg)](https://github.com/felipecastillo-b/serverctl/actions/workflows/ci.yml)
[![Go 1.26.11+](https://img.shields.io/badge/Go-1.26.11+-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

[![serverctl demo: attention panel, guarded service restart, journal and detail copy](docs/assets/demo.gif)](docs/assets/demo.gif)

One SSH session, one binary: dashboard, processes, services and journal, storage,
network, packages, sessions and containers. Read-only by default, with every
mutation whitelisted, confirmed, polkit-gated and audited.

Built for sysadmins and homelab operators who manage one Linux host at a time and
want `htop`, `systemctl` and `journalctl` in one keyboard-driven screen. Not a
fleet manager, a metrics database, a web UI or a replacement for btop, Glances or
Cockpit — see [Who it is for](#who-it-is-for) and
[What serverctl is not](#what-serverctl-is-not).

**Install:** one line into `~/.local/bin`, checksum-verified and no sudo:

```bash
curl -fsSL https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh | sh
```

[Review the script first](install.sh) or use [another method](#install).

**Status:** [v0.23.0](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.23.0)
(2026-12-10) · [Releases](https://github.com/felipecastillo-b/serverctl/releases) ·
[Roadmap](ROADMAP.md) · [Architecture](ARCHITECTURE.md)

## Who it is for

- **Sysadmins and homelab operators** who manage one Linux host at a time and
  want the daily triage loop in one terminal.
- **SSH-first workflows**: you already work in a terminal and do not want a
  browser, a daemon or an agent on the host.
- **Read-only-first operators**: you want to inspect first and act only through
  explicit, confirmed, audited actions.
- **systemd hosts on glibc 2.34+**: Arch Linux is the verified platform;
  Debian/Ubuntu and Fedora/RHEL package counts are fixture-tested.

## Who it is not for

- **Fleets and multi-host dashboards.** Use Cockpit, Grafana or a
  configuration-management tool.
- **Historical metrics and alerting.** Use Netdata, Prometheus or Grafana.
- **Web-first teams.** Use Cockpit.
- **Deep systemd unit authoring.** Use systemctl-tui.
- **Package management.** Use your package manager, or Cockpit where PackageKit
  is available.

## Why serverctl?

You already have `ssh`, `htop`, `systemctl` and `journalctl`. serverctl is for the
moment you want all of them in one screen — and a safe way to act on what you
see — without installing a web UI, a metrics stack or a configuration-management
tool.

### How serverctl compares

| Tool | Best at | Choose it if... |
|------|---------|-----------------|
| **serverctl** | Single-host terminal admin: monitoring, services, journal, storage, network, packages, sessions and containers in one TUI | You manage one Linux host over SSH and want read-only defaults with guarded, audited actions |
| **[btop](https://github.com/aristocratos/btop)** | Resource monitoring and process signals | You want the most polished resource monitor and nothing else |
| **[Glances](https://github.com/nicolargo/glances)** | Cross-platform monitoring with a web UI, client/server mode and exports | You need metrics from more than one host, a browser view or metrics export |
| **[Cockpit](https://cockpit-project.org/)** | Web-based multi-host administration, including package updates | You want a browser UI, fleet dashboards or point-and-click package management |
| **[systemctl-tui](https://github.com/rgwood/systemctl-tui)** | Focused systemd browsing, unit actions, timers and unit-file editing | You want a systemd specialist and do not need monitoring, storage or network |
| **ssh + coreutils** | The smallest possible surface | You want no TUI and no extra binary |
| **[Netdata](https://github.com/netdata/netdata) / [Grafana](https://grafana.com/)** | Historical metrics, dashboards and alerting | You need history and alerting, not live single-host triage |

serverctl is terminal-native, single-binary and daemonless. It is read-only by
default; every mutation is whitelisted, confirmed, polkit-gated and audited. It
has no history and no multi-host view. btop and systemctl-tui can act on the
host; Glances needs an external store for history; Cockpit's package updates
depend on PackageKit.

Full comparison and when each tool is the better choice:
[docs/comparison.md](docs/comparison.md).

## What serverctl is not

- **Not a multi-host or fleet manager.** It manages the host it runs on; there is
  no inventory, fan-out or central dashboard.
- **Not a metrics database.** It shows live state only; there is no history,
  retention or alerting.
- **Not a web UI or remote API.** It is a terminal application; there is no
  browser front end, daemon or HTTP API.
- **Not a package manager.** It counts installed packages; it does not list,
  install, upgrade or remove them.
- **Not a systemd unit editor.** It lists units and performs guarded
  start/stop/restart actions; it does not edit unit files or manage timers.
- **Not a replacement for btop, Glances or Cockpit.** They are better at pure
  monitoring, cross-platform metrics or web-based multi-host administration;
  serverctl is the single-host terminal alternative.

## Requirements

- **Linux with systemd.** The services and journal screens read systemd over
  D-Bus and sdjournal. Arch Linux is the verified platform today; the dpkg and
  rpm package-count adapters are fixture-tested.
- **glibc 2.34+.** Released binaries are dynamically linked. musl/Alpine is not
  supported.
- **Containers are optional.** The module reads a local Docker or Podman socket
  when one exists; no container daemon is required for the rest of the app.
- **Go 1.26.11+ and the systemd headers** only if you build from source.

## Install

| Method | How | Notes |
|--------|-----|-------|
| **One-line installer** (recommended) | `curl -fsSL https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh \| sh` | Installs the latest release into `~/.local/bin` after verifying the release checksum; it never uses sudo. `--dir DIR` changes the target and `--version vX.Y.Z` pins a release. |
| **Manual download** | Download `serverctl_<version>_linux_amd64.tar.gz` or `..._arm64.tar.gz` and `checksums.txt` from [Releases](https://github.com/felipecastillo-b/serverctl/releases), run `sha256sum -c checksums.txt`, unpack, and put `serverctl` on your `PATH` | Linux amd64/arm64; glibc 2.34+. |
| **Debian/Ubuntu package** | `sudo apt install ./serverctl_<version>_amd64.deb` | Release asset, not an apt repository; unsigned and no automatic updates. arm64 uses `serverctl_<version>_arm64.deb`. |
| **Fedora package** | `sudo dnf install ./serverctl-<version>-1.x86_64.rpm` | Release asset, not a dnf repository; unsigned and no automatic updates. aarch64 uses `...-1.aarch64.rpm`. |
| **From source** | `git clone https://github.com/felipecastillo-b/serverctl.git && cd serverctl && make build` | Go 1.26.11+ and the systemd headers: `systemd-libs` on Arch, `libsystemd-dev` on Debian/Ubuntu. |
| **Arch Linux** | Use the one-line installer or the manual tarball | The AUR package is not published: registrations are disabled and the PKGBUILD is parked at v0.2.0 metadata in `packaging/aur/`; `makepkg` is not a supported path. |

The one-line installer is a shell script; review it first if you prefer:

```bash
curl -fsSLO https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh
less install.sh
sh install.sh
```

It verifies the release asset against `checksums.txt`, which catches a corrupted
download but does not prove who published the release. The manual download is
the equivalent path without piping a script into a shell. Full options, package
upgrades and uninstall are in [docs/installation.md](docs/installation.md).

The source build lands in `bin/serverctl`; see [Usage](#usage) for the flags.

## Screens

| | |
|:---:|:---:|
| ![Dashboard: attention panel, CPU, memory, load, hardware and sensors](docs/assets/dashboard.png) | ![Processes: sortable table with filtering and signals](docs/assets/processes.png) |
| ![Services: systemd units with state and health summary](docs/assets/services.png) | ![Storage: mounts, filesystems and threshold-colored usage](docs/assets/storage.png) |
| ![Network: interfaces, ports and connections with a view switcher](docs/assets/network.png) | |

## Features

- Host identity: `user@host` in the header, right-aligned and dropped cleanly on narrow terminals
- Deterministic `--demo` mode: curated fixtures for every screen, simulated actions, and no system or audit access
- Copy any detail, log entry or selected table row with `y` (OSC52 by default; optional `wl-copy`/`xclip`/`xsel` fallback)
- Built-in themes: dark, light, dracula, nord, gruvbox, catppuccin (Mocha), solarized (Dark), tokyo-night and high-contrast, selected with the `theme` config key or switched at runtime from the command palette
- Accessibility: a `high-contrast` preset and `NO_COLOR` support that disables color while reverse-video and glyph cues keep the selection visible
- Dashboard attention panel: failed units, filesystems at or above 85%, load over core capacity and recent failed SSH attempts, with `enter` jumping to the owning module
- Dashboard overview: CPU, memory, load, uptime, kernel, hardware summary
- Process list with sort/filter, mouse-wheel navigation, confirmed signal actions, and drill-down details
- systemd services (start/stop/restart via D-Bus) with mouse-wheel navigation, a journal log viewer with keyboard/mouse selection and multi-line entry details, and drill-down details
- Screen stack with scrollable detail views: process, unit and log-entry drill-down; `esc` pops
- Palette actions: TERM/KILL/HUP process signals and unit lifecycle, root-confirmed and audited
- Per-screen action keybindings via the `screen_keys` config section
- Storage: disks, partitions and usage with sort/filter, threshold-colored usage, empty states, and mouse-wheel navigation
- Network: interfaces, live traffic, listening ports and active connections, with a view switcher, sort/filter, empty states, and mouse-wheel navigation
- Installed package count via pacman, dpkg or rpm
- Users and login sessions (logind D-Bus, utmp fallback)
- SSH login attempt audit (journal, auth log and wtmp fallbacks)
- Containers: Docker and Podman listings from the local socket, with state, image and uptime
- Hardware sensors via hwmon: grouped by chip, aligned, color-coded by temperature, and ordered by dashboard usefulness

## Usage

```bash
bin/serverctl                  # launch the TUI (q or ctrl+c quits, ? help, ctrl+p palette)
NO_COLOR=1 bin/serverctl       # no color; reverse-video selection cues stay
bin/serverctl -demo            # deterministic demo data; no system access, actions simulated
bin/serverctl -config FILE     # launch with a specific config file
bin/serverctl -version         # print the build version and exit
bin/serverctl doctor           # read-only first-run diagnostics with exact fixes
```

Demo mode renders curated fixtures for every screen and a fixed
`demo@serverctl-demo` identity, with simulated process and unit actions. It
never reads `/proc`, `/sys`, D-Bus, the journal or local sockets, and never
writes the audit log, so it is safe for screenshots and for exploring the TUI
on a machine you do not want to inspect.

`y` copies the open detail, the selected log entry, or the selected row of
any table. A table row copies as one tab-separated line in the table's column
order, with whole values even when the pane clips them. Copies go through
OSC52 by default. tmux must allow clipboard passthrough (`set-clipboard on`),
and terminals that ignore OSC52 leave the clipboard unchanged; the transient
`copied` note means the sequence was emitted, not that the terminal accepted
it.

If your terminal drops OSC52 but serverctl runs on the same machine as your
desktop session, opt into a local clipboard tool with `clipboard_fallback:
auto` (or pin `wl-copy`, `xclip` or `xsel`). The tool receives the text on
stdin; when it is missing or fails, serverctl still emits OSC52. The fallback
runs on the machine where serverctl runs, so over SSH to a headless server it
cannot reach your laptop clipboard. It also executes whatever binary that
name resolves to in `PATH` with your privileges; enable it only on hosts you
trust, and note that X11 clipboard contents are readable by other local GUI
clients and may be persisted by clipboard managers.

## Configuration

serverctl reads `$XDG_CONFIG_HOME/serverctl/config.yaml` (usually
`~/.config/serverctl/config.yaml`); `-config` overrides the location. A missing
file is fine: the built-in defaults apply. Invalid values fail before the TUI
starts.

```yaml
theme: dark              # dark | light | dracula | nord | gruvbox | catppuccin | solarized | tokyo-night | high-contrast
# clipboard_fallback: auto  # opt-in: auto | wl-copy | xclip | xsel; empty/osc52 = OSC52 only
refresh_seconds: 2       # shell-wide cadence for Dashboard/Processes
intervals:               # per-chain self-tick cadences, in seconds
  services: 5
  logs: 1
  storage: 30
  attention: 30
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

`theme` selects one of the built-in presets; palette colors are fixed, so
contrast stays testable. The command palette (`ctrl+p`) also lists the presets
and applies one for the current session without writing the config file.
A non-empty `NO_COLOR` (or `CLICOLOR=0`) disables color: serverctl renders
with a colorless palette and emits no color sequences, and the color presets
are hidden from the command palette because they would reintroduce color.
Reverse video and glyphs keep the layout legible: the header bar and sidebar
selection reverse, and the table cursor row, log selection and palette row
reverse as well.
`keys` and `screen_keys` change only the actions you list; omitted actions keep
their built-in defaults. The configurable screen
actions are listed in [ARCHITECTURE.md](ARCHITECTURE.md) §6; table and
viewport navigation keys are built-in. Mutating actions also write the local
audit trail at `$XDG_STATE_HOME/serverctl/audit.log` (default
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
  a modal, and audited locally — there is no generic command runner. Before a
  lifecycle action, serverctl asks polkit (read-only) whether the action can
  run without an authentication agent. When polkit would require interactive
  authentication, the modal explains why and shows the exact equivalent
  `sudo systemctl <verb> <unit>` command; press `c` to copy it. The warning is
  advisory: `y` still tries the action, and the post-failure hint remains.

From an active local session most distros let administrative users manage units
without a password, but any session without a retained authorization — SSH,
a text console without an agent, or a headless TTY — can still need
authentication. serverctl deliberately ships no polkit authentication agent and
never handles passwords. For a one-off action use `sudo systemctl`; to let
serverctl perform actions over SSH, grant the right with a polkit rule. The rule
and the exact steps are in
[docs/troubleshooting.md](docs/troubleshooting.md#service-actions-over-ssh-fail-polkit).

## Troubleshooting

If a screen is empty or an action fails, run `serverctl doctor`. It is a
read-only diagnostic: it checks systemd/D-Bus, journal access, Docker/Podman
sockets, hardware sensors, package-manager detection, the config file,
terminal clipboard support and the Linux/glibc floor. Every line is PASS, WARN
or FAIL with the exact next command; the command exits non-zero on FAIL, so it
is safe to paste into a bug report.

The full symptom → cause → first action guide is
[docs/troubleshooting.md](docs/troubleshooting.md): polkit over SSH, journal
groups, container socket permissions, OSC52/tmux clipboard, the glibc 2.34+ and
systemd floors, and the AUR status. Install-time issues (unsupported libc, old
glibc, `PATH`) are covered in
[docs/installation.md](docs/installation.md#troubleshooting).

## Project docs

| Document | Contents |
|----------|----------|
| [ARCHITECTURE.md](ARCHITECTURE.md) | Layers, modules, data sources, security model, testing strategy |
| [ROADMAP.md](ROADMAP.md) | Delivered milestones, release policy, known limitations and proposed roadmap |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Workflow, commit conventions, quality and security gates |
| [SECURITY.md](SECURITY.md) | Supported versions and the private vulnerability reporting channel |
| [docs/installation.md](docs/installation.md) | Installer options, manual downloads, packages, updates and uninstall |
| [docs/troubleshooting.md](docs/troubleshooting.md) | Known failures and limitations, each with the first action or an explicit "not supported" |
| [docs/](docs/README.md) | Screenshot and demo assets, and how to regenerate them |

## Development

```bash
make build   # build bin/serverctl
make test    # run all tests
make lint    # run golangci-lint
make help    # list every target
```

## License

[MIT](LICENSE) © Felipe Castillo
