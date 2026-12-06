# serverctl Roadmap

**Current release: [v0.18.0](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.18.0) (2026-12-06).**
Milestones M0–M8 shipped in v0.1.0; v0.2.0 fixed hardware sensor detection and
added usefulness ordering; v0.2.1 delivered the M9 hardening batch; v0.3.0
delivered M10 portability; v0.4.0 delivered M11 containers; v0.5.0 shipped the
M12 SMART slice, and v0.5.1 removed it because SMART reads require root or
`CAP_SYS_RAWIO` and the project does not escalate or require extra system
configuration; v0.6.0 delivered M13 UX depth; v0.6.1 fixed table column
separation; v0.7.0 improved dashboard readability; v0.8.0 improved the
processes panel with a pane-wide aligned table, empty-filter states,
sort-to-top selection, and one-row-per-notch wheel navigation; v0.9.0 improved
the services panel with mouse-wheel scrolling, a color-coded health summary,
empty states, and sort-to-top selection; v0.10.0 improved the logs panel with
a shared keyboard/mouse selection cursor, one-row-per-notch wheel navigation,
explicit follow pause/resume, paused-position and no-match status, and
idle-round render caching; v0.11.0 fixed the storage panel: rows no longer
overlay the sidebar, fast module switches leave no stale content, usage
quantities are right-aligned and threshold-colored, empty views explain
themselves, and the table and module sidebar scroll with the mouse wheel;
v0.12.0 improved the network panel: a visible view switcher, mouse-wheel
navigation, per-view empty states, filter clearing, sort-to-top selection, and
active-view-only re-rendering; v0.14.0 bundles the P1 first-impression docs,
P2 operational trust — `user@host` in the header, scrollable detail views,
multi-line journal entry details, and confirmation-gated SIGHUP, documented in
ARCHITECTURE §6 — and the P3 attention panel: a dashboard strip for failed
units, filesystems at or above 85%, load over core capacity and recent failed
SSH attempts, with `enter` jumping to the owning module. The planned v0.13.0
tag was never created, so v0.14.0 carries all three. v0.14.1 bounded the
attention sources with collection timeouts and refreshed the README assets;
v0.14.2 is the P3.5 polling-efficiency patch: live `ListUnits` state with
`ListUnitFiles` metadata cached for five minutes and a loaded-units-only
attention round; v0.14.3 is the P5 repository-and-CI-trust patch:
`SECURITY.md`, Dependabot, the race detector in CI, published coverage and a
weekly vulnerability scan; v0.15.0 is the Users-table patch: the attempts
listing keeps its `RESULT` verdicts under a color terminal, and the table gains
the one-row mouse-wheel navigation the other panels already offer, with the Go
dependency bump merged after v0.14.3 riding along; v0.16.0 is the theme
release: dark, light, dracula, nord and gruvbox palettes, selectable from the
config file or switched at runtime from the command palette; v0.17.0 is the
demo release: deterministic `--demo` fixtures, safe simulated actions,
source-decoupled Dashboard/Processes goldens, and reproducible VHS assets;
v0.18.0 is the copy release: `y` copies a rendered detail or the selected log
entry through OSC52, with injected copy support and transient feedback. This
document covers what is delivered, how work flows, the live bug queue, and the
milestones ahead.
P6 is complete: its planned slices shipped through v0.18.0. New polish items
would start a fresh queue.

## 1. How we work

- Every change: GitHub Issue → feature branch → Pull Request (English titles
  and descriptions, `Closes #N`).
- Commit messages follow Conventional Commits.
- PRs are review-sized, around ≤ 400 changed lines; larger work is split into
  stacked PRs.
- All code and documentation are MIT licensed.

### Release policy (0.x)

- Bug-fix-only batches tag patch releases: `v0.7.1`, `v0.7.2`, ...
- The first new feature or visible change bumps MINOR: `v0.14.0`.
- Docs-only changes ride along with the next release and do not need a tag.
- Tags are annotated (`serverctl vX.Y.Z — summary`); the release workflow
  publishes automatically on tag push.

### Bug intake

Anything found in daily use gets a GitHub issue labeled `bug`, with machine
context (distro, kernel, hardware) and the exact command/state that triggered
it. Fixes are grouped into the next patch batch and released per the policy
above. §3 keeps the notable known limitations in one place; the authoritative
queue is GitHub issues.

## 2. Delivered

| Milestone | Scope | Shipped in |
|-----------|-------|------------|
| M0 — Repo & tooling | README, CONTRIBUTING, Makefile, CI (build/vet/lint/test), goreleaser scaffold | v0.1.0 |
| M1 — TUI shell | Config load, dark/light theme, router, sidebar, keymap, help overlay, mouse wiring, quit | v0.1.0 |
| M2 — Dashboard overview | CPU, RAM, uptime, load, kernel, hardware summary, sensors | v0.1.0 |
| M3 — Processes | List with sort/filter, signal actions with confirmation | v0.1.0 |
| M4 — Services & logs | systemd unit list, start/stop/restart, journal viewer | v0.1.0 |
| M5 — Storage & network | Disks/partitions/usage, interfaces/traffic, ports/connections | v0.1.0 |
| M6 — Packages & access | Installed count (Arch), users/sessions, SSH attempt audit | v0.1.0 |
| M7 — UX polish | Command palette, configurable intervals, error/stale surfaces, theme refinement | v0.1.0 |
| M8 — Release engineering | goreleaser pipeline, PKGBUILD parked, docs, v0.1.0 | v0.1.0 |
| M9 — Hardening & release hygiene | Runner pin, action bumps, PR-retarget CI, v0.2.0 docs accuracy, UI clipping papercuts | v0.2.1 |
| M10 — Portability | dpkg/rpm package-count adapters, logind sessions with utmp fallback, SSH attempt fallbacks and socket-activated sshd matching | v0.3.0 |
| M11 — Containers | Read-only Docker/Podman module: container list, state, image and uptime over the local compat API socket | v0.4.0 |
| M13 — UX depth | Screen stack and detail views, palette process/unit actions with root confirmation and audit, full mouse parity, configurable screen keys | v0.6.0 |
| P1 — First impression | README hero GIF and screenshots, "Why serverctl" comparison, install matrix, docs home | v0.14.0 |
| P2 — Operational trust | `user@host` header, scrollable detail views, multi-line journal entry details, confirmation-gated SIGHUP, ARCHITECTURE §6 | v0.14.0 |
| P3 — Attention panel | Dashboard strip for failed units, filesystems ≥85%, load over core capacity and recent failed SSH attempts; `enter` jumps to the owning module | v0.14.0 |
| P3.5 — Polling efficiency | Services live `ListUnits` + five-minute `ListUnitFiles` cache, loaded-units-only attention, call-count tests | v0.14.2 |
| P5 — Repository and CI trust | Security policy and private reporting, Dependabot updates, race detector in CI, coverage artifact, weekly vulnerability scan | v0.14.3 |
| P6.1 — Theme presets | Built-in dracula/nord/gruvbox palettes, config enum, runtime command-palette switching, contrast tests | v0.16.0 |
| P6.2 — Demo fixtures + VHS | Deterministic `--demo` data and fake ports, Dashboard/Processes source decoupling, simulated actions with no system/audit access, demo goldens, demo-backed README assets | v0.17.0 |
| P6.3 — Copy/export | Copy rendered details and selected log entries with `y` over OSC52, injected copier, transient feedback, terminal/tmux caveat | v0.18.0 |

Post-release work: **v0.2.0** — sensors were undetected on all real hardware
(sysfs symlink walk bug) and now render ordered by usefulness
([#40](https://github.com/felipecastillo-b/serverctl/issues/40),
[#41](https://github.com/felipecastillo-b/serverctl/pull/41)). **v0.2.1** —
M9: CI runner pin and action bumps, CI re-runs on PR retarget, long-error and
footer clipping fixed, docs aligned to v0.2.0 ([#42](https://github.com/felipecastillo-b/serverctl/issues/42)).
**v0.3.0** — M10: multi-distro package counts, logind sessions, SSH attempt
fallbacks ([#44](https://github.com/felipecastillo-b/serverctl/issues/44),
[#45](https://github.com/felipecastillo-b/serverctl/pull/45),
[#46](https://github.com/felipecastillo-b/serverctl/pull/46),
[#47](https://github.com/felipecastillo-b/serverctl/pull/47)).
**v0.4.0** — M11: read-only Docker/Podman containers over the local compat API
socket ([#49](https://github.com/felipecastillo-b/serverctl/issues/49),
[#50](https://github.com/felipecastillo-b/serverctl/pull/50),
[#51](https://github.com/felipecastillo-b/serverctl/pull/51),
[#52](https://github.com/felipecastillo-b/serverctl/pull/52),
[#53](https://github.com/felipecastillo-b/serverctl/pull/53)).
**v0.5.0** — M12 (SMART slice): optional `smartctl` disk health, removed in
v0.5.1 ([#55](https://github.com/felipecastillo-b/serverctl/issues/55),
[#56](https://github.com/felipecastillo-b/serverctl/pull/56),
[#57](https://github.com/felipecastillo-b/serverctl/pull/57),
[#58](https://github.com/felipecastillo-b/serverctl/pull/58),
[#59](https://github.com/felipecastillo-b/serverctl/pull/59),
[#60](https://github.com/felipecastillo-b/serverctl/pull/60)).
**v0.5.1** — removed the Health module: SMART reads need root or
`CAP_SYS_RAWIO` and no unprivileged path is in scope
([#61](https://github.com/felipecastillo-b/serverctl/issues/61),
[#62](https://github.com/felipecastillo-b/serverctl/pull/62)).
**v0.6.0** — M13: screen stack and detail views, row/log mouse parity,
root-confirmed palette actions for process signals and unit lifecycle with an
audit trail, and `screen_keys` per-screen action bindings
([#63](https://github.com/felipecastillo-b/serverctl/issues/63); delivered in
stacked PRs #64–#77). **v0.6.1** — table columns gained a one-cell gutter so a
value that fills its column no longer touches the next one
([#80](https://github.com/felipecastillo-b/serverctl/issues/80)).
**v0.7.0** — dashboard readability: load averages normalized against core
capacity, per-core CPU as aligned bars (up to eight cores) or a heatmap,
aligned memory/swap rows with percentages, and sensor names grouped with
color-coded temperatures
([#84](https://github.com/felipecastillo-b/serverctl/pull/84)).
**v0.8.0** — processes readability: a pane-wide table with aligned numeric
columns, empty-filter states, sort changes that land on the first row, and
one-row-per-notch mouse-wheel navigation
([#85](https://github.com/felipecastillo-b/serverctl/issues/85),
[#86](https://github.com/felipecastillo-b/serverctl/pull/86)).
**v0.9.0** — services readability: one-row-per-notch mouse-wheel navigation,
a color-coded health summary, empty states, and sort changes that land on the
first unit
([#87](https://github.com/felipecastillo-b/serverctl/pull/87)).
**v0.10.0** — logs panel: a shared keyboard/mouse selection cursor,
one-row-per-notch wheel navigation, explicit follow pause/resume,
paused-position and no-match status, and idle-round render caching
([#88](https://github.com/felipecastillo-b/serverctl/issues/88),
[#89](https://github.com/felipecastillo-b/serverctl/pull/89)).
**v0.11.0** — storage panel: fixed table rendering that overlaid the
sidebar and stale-screen ghosting after fast module switches, restored
threshold-colored `USE%` with right-aligned quantities, added per-view empty
states and `esc` filter clearing, and added mouse-wheel navigation for the
table and the module sidebar
([#91](https://github.com/felipecastillo-b/serverctl/issues/91),
[#92](https://github.com/felipecastillo-b/serverctl/pull/92)).
**v0.12.0** — network panel: a persistent Interfaces/Ports/Connections
switcher with a marked active view, mouse-wheel navigation, per-view empty
states, `esc` filter clearing, sort changes that land on the first row, and
active-view-only re-rendering
([#94](https://github.com/felipecastillo-b/serverctl/issues/94),
[#95](https://github.com/felipecastillo-b/serverctl/pull/95)).
**v0.14.0** — P1 first impression, P2 operational trust and P3 attention
panel (the planned v0.13.0 tag was never created, so this release bundles all
three): a README hero with current screenshots, a "Why serverctl" comparison,
an install matrix and a `docs/` home
([#98](https://github.com/felipecastillo-b/serverctl/pull/98)); `user@host` in
the header, scrollable detail views, multi-line journal entry details, and
confirmation-gated SIGHUP, with ARCHITECTURE §6 updated
([#99](https://github.com/felipecastillo-b/serverctl/issues/99),
[#100](https://github.com/felipecastillo-b/serverctl/pull/100),
[#101](https://github.com/felipecastillo-b/serverctl/pull/101),
[#102](https://github.com/felipecastillo-b/serverctl/pull/102)); and the P3
attention panel: a slow dashboard chain for failed units, filesystems at or
above 85%, load over core capacity and recent failed SSH attempts, with
selectable category rows and `enter` jumping to the owning module's attention
data ([#103](https://github.com/felipecastillo-b/serverctl/issues/103)).
**v0.14.1** — bounded the attention sources with collection timeouts and
refreshed the README assets
([#108](https://github.com/felipecastillo-b/serverctl/issues/108),
[#109](https://github.com/felipecastillo-b/serverctl/pull/109)).
**v0.14.2** — P3.5 polling efficiency: Services refreshes live unit state with
`ListUnits` and caches `ListUnitFiles` enablement metadata for five minutes
(single-flight, last-good on error), while the dashboard attention panel reads
loaded units only, removing the systemd PID1 CPU spikes
([#110](https://github.com/felipecastillo-b/serverctl/issues/110),
[#111](https://github.com/felipecastillo-b/serverctl/pull/111)).
**v0.14.3** — P5 repository and CI trust: `SECURITY.md` with private
vulnerability reporting, dependency alerts and Dependabot updates for Go
modules and Actions ([#113](https://github.com/felipecastillo-b/serverctl/issues/113),
[#114](https://github.com/felipecastillo-b/serverctl/pull/114)); then the race
detector in CI, the rate-window test made deterministic with an injected clock,
coverage published as a workflow artifact and a weekly non-blocking
`govulncheck` ([#116](https://github.com/felipecastillo-b/serverctl/pull/116)).
**v0.15.0** — the Users-table patch: the attempts listing keeps its `RESULT`
verdicts under a color terminal — table cells stay plain and the verdict is
painted after the widget renders, because `bubbles/table` truncates cell
values by rune width and cut the pre-styled SGR mid-sequence — and the table
gains one-row mouse-wheel navigation in both the sessions and attempts views
([#118](https://github.com/felipecastillo-b/serverctl/issues/118),
[#119](https://github.com/felipecastillo-b/serverctl/pull/119)). The Go
minor/patch dependency bump merged after v0.14.3 rides along
([#115](https://github.com/felipecastillo-b/serverctl/pull/115)).
**v0.17.0** — P6.2 demo mode: `internal/demo` fixtures and fake ports behind a
new `--demo` flag, fixed `demo@serverctl-demo` identity, Dashboard and
Processes source decoupling, simulated actions that never touch the system or
the audit log, end-to-end goldens, and README assets re-recorded from the
deterministic data ([#124](https://github.com/felipecastillo-b/serverctl/issues/124),
[#125](https://github.com/felipecastillo-b/serverctl/pull/125),
[#126](https://github.com/felipecastillo-b/serverctl/pull/126),
[#127](https://github.com/felipecastillo-b/serverctl/issues/127),
[#128](https://github.com/felipecastillo-b/serverctl/pull/128)).
**v0.18.0** — P6.3 copy/export: `y` copies a rendered detail or the selected
log entry through `termenv`/OSC52, with an injected copier for tests and demo
mode, a transient `copied` note, a configurable Logs copy action, and the
terminal/tmux caveat documented
([#130](https://github.com/felipecastillo-b/serverctl/issues/130),
[#131](https://github.com/felipecastillo-b/serverctl/pull/131)).

### Released versions

| Tag | Date | Highlights |
|-----|------|------------|
| [`v0.1.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.1.0) | 2026-10-14 | First release: all eight modules, palette, themes, packaging pipeline |
| [`v0.2.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.2.0) | 2026-10-15 | Sensors detected on real hardware + ordered by usefulness |
| [`v0.2.1`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.2.1) | 2026-10-29 | M9: CI hardening, UI clipping papercuts, v0.2.0 docs accuracy |
| [`v0.3.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.3.0) | 2026-10-30 | M10: dpkg/rpm counts, logind sessions, SSH attempt fallbacks |
| [`v0.4.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.4.0) | 2026-10-30 | M11: read-only containers module (Docker/Podman) |
| [`v0.5.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.5.0) | 2026-11-02 | M12 SMART: added then removed in v0.5.1 |
| [`v0.5.1`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.5.1) | 2026-11-02 | Removed the SMART disk-health module: requires root/CAP_SYS_RAWIO |
| [`v0.6.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.6.0) | 2026-11-02 | M13: screen stack/detail views, mouse parity, root-confirmed palette actions, screen keys |
| [`v0.6.1`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.6.1) | 2026-11-02 | Fixed table column separation: one-cell gutter between every column |
| [`v0.7.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.7.0) | 2026-11-20 | Dashboard readability: normalized load, per-core CPU table/heatmap, aligned memory/swap, grouped sensor temperatures |
| [`v0.8.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.8.0) | 2026-11-23 | Processes readability: pane-wide aligned table, empty states, sort-to-top selection, one-row wheel scrolling |
| [`v0.9.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.9.0) | 2026-11-25 | Services readability: one-row wheel scrolling, color-coded health summary, empty states, sort-to-top selection |
| [`v0.10.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.10.0) | 2026-11-30 | Logs panel: keyboard/mouse selection, one-row wheel navigation, explicit follow, idle-round render caching |
| [`v0.11.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.11.0) | 2026-11-30 | Storage panel: fixed sidebar overlay and stale-screen ghosting, right-aligned threshold-colored usage, empty states, wheel navigation for table and sidebar |
| [`v0.12.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.12.0) | 2026-11-30 | Network panel: visible Interfaces/Ports/Connections switcher, mouse-wheel navigation, empty states, filter clearing, sort-to-top selection |
| [`v0.14.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.14.0) | 2026-12-01 | P1 first impression + P2 operational trust + P3 attention panel (bundles the never-tagged v0.13.0 work): README hero, `user@host` header, scrollable details, confirmation-gated SIGHUP, dashboard attention strip with module jumps |
| [`v0.14.1`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.14.1) | 2026-12-01 | Attention sources bounded with collection timeouts; refreshed README assets |
| [`v0.14.2`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.14.2) | 2026-12-01 | P3.5 polling efficiency: live `ListUnits` + five-minute `ListUnitFiles` cache, loaded-units-only attention; systemd PID1 spikes removed |
| [`v0.14.3`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.14.3) | 2026-12-03 | P5 repository and CI trust: `SECURITY.md` and private reporting, Dependabot, race detector in CI, coverage artifact, weekly `govulncheck` |
| [`v0.15.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.15.0) | 2026-12-03 | Users table: attempts verdicts render correctly on color terminals, one-row wheel scrolling; Go dependency bump |
| [`v0.16.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.16.0) | 2026-12-04 | Theme presets: dracula, nord and gruvbox palettes, runtime command-palette switching |
| [`v0.17.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.17.0) | 2026-12-05 | P6.2 demo mode: deterministic `--demo` fixtures, simulated actions, demo goldens, reproducible README assets |
| [`v0.18.0`](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.18.0) | 2026-12-06 | P6.3 copy/export: `y` copies details and selected log entries via OSC52, transient feedback, terminal/tmux caveat |

### Shipped modules

Dashboard (system, hardware, sensors), Processes, Services, Logs, Storage,
Network, Packages, Users, Containers — under a command palette (module jumps,
theme presets and root-confirmed process and unit actions), a screen stack
with detail views, keyboard and mouse navigation, configurable per-screen
action keys, five built-in themes (dark, light, dracula, nord and gruvbox)
switchable at runtime, and per-module refresh intervals via config. Package
counting adapts to pacman, dpkg and rpm hosts; sessions prefer logind with a
utmp fallback; SSH attempts read the journal with auth-log and wtmp fallbacks;
containers read the local Docker-compatible daemon, rootless sockets first. A
deterministic `--demo` mode renders curated fixtures with simulated actions,
so the README assets and safe exploration never need a live host. Details and
the selected log entry copy with `y` over OSC52.

## 3. Known limitations

Tracked, not forgotten. New field findings join this table and get a GitHub
issue labeled `bug`.

| Area | Limitation / deferred item | Status |
|------|---------------------------|--------|
| Sensors | Temperature-only; chips outside the tier table still render, sorted last (extend the table as hardware appears) | by design |
| Sensors | No fan/voltage/current readings yet | not planned |
| SMART | Removed in v0.5.1: SMART reads require root or CAP_SYS_RAWIO, and serverctl does not escalate or require extra system configuration | out of scope |
| Services | Unit mutations over SSH usually fail — polkit treats SSH sessions as non-local; no auth agent | open |
| Logs | Journal visibility depends on the user's groups | environment |
| Cadence | Self-ticked collector chains pause while their screen is inactive | by design (for now) |
| Performance | Services used to call `ListUnitFiles` on every refresh and attention round; on the audit host (systemd 262, 2 cores, 658 `.service` files) one call cost ~1.4–1.8 s of PID1 CPU, so systemd spiked every 5 s on Services and on dashboard entry. v0.14.2 caches the file metadata for 5 min and the attention panel reads `ListUnits` only | fixed in v0.14.2 |
| Packages | Count only (no per-package listing); pending updates are out of scope (they need elevated tooling or extra dependencies) | by design |
| Packages | dpkg/rpm adapters are fixture-tested only — no live Debian/RHEL host in the loop | environment |
| Access | wtmp fallback rows are successful remote logins only; they cannot prove the service was SSH | by design |
| Containers | Local Docker-compatible unix socket only; lifecycle actions, remote daemons and detail views are out of scope | by design |
| Attention | Counts failed `.service` units only, matching the Services screen; failed mounts, sockets and timers are not surfaced | by design (P3) |
| Attention | Failed SSH attempts are bounded by the Users collector's 200-entry window, so the panel count is a lower bound on a very busy host | by design (P3) |
| Keybindings | Table and viewport navigation keys (arrows, pgup/pgdown, home/end, half-page) are built-in; `screen_keys` covers action bindings only | by design (M13) |
| Delivery | AUR publication blocked — registrations are disabled on the site; the parked PKGBUILD tracks release metadata only | blocked |
| Delivery | Released binaries are dynamically linked and require glibc 2.34 (verified on v0.12.0); the static/musl proposal (P4) was cancelled on 2026-12-01 and the floor is accepted by design | by design |

## 4. Proposed milestones (v0.8.0 onward)

The 2026-12-01 audit of v0.12.0 found the engineering baseline sound: build,
vet, lint and tests are green, statement coverage is 87.6%, and the running
TUI measured around 1–2% CPU and 16–20 MB RSS on the audit host. A post-P3
field report separated the TUI cost from the daemon cost: `ListUnitFiles` on
every Services refresh and attention round burns ~1.4–1.8 s of systemd PID1
CPU per call on the same host, so P3.5 delivered polling efficiency first.
P4 (real portability) was evaluated afterwards and cancelled: the maintainer
accepts the current systemd and glibc scope. The remaining gaps are
distribution and a few daily-use affordances. P6 is now the active queue;
on 2026-12-04 the maintainer fixed its slice order: theme presets first,
reproducible demo fixtures second, copy/export third. Each slice becomes a
GitHub Issue before implementation, and an item marked **architecture**
updates the named document before code. AUR publication remains blocked
(§3) and is not part of the queue.

- [x] **P1 — First impression** (docs): README hero with current
      screenshots and a short GIF, a "Why serverctl" comparison, an
      install matrix, and a shorter status block; add a `docs/` home for
      the assets. Highest visibility per hour.
- [x] **P2 — Operational trust** (UI): `user@host` in the header,
      scrollable detail views, multi-line journal messages in the entry
      detail, and SIGHUP exposed (confirmation-gated) or removed.
      **architecture** §6.
- [x] **P3 — Attention panel** (product): dashboard strip for failed
      units, filesystems at or above 85%, load above core capacity, and
      recent failed SSH attempts; slow cadence; `enter` jumps to the
      owning module. Extends **architecture** §3/§5.
- [x] **P3.5 — Polling efficiency** (performance): remove the systemd PID1
      CPU spikes measured after P3. Root cause (v0.14.1): `System.Units()`
      called `ListUnits` plus `ListUnitFiles` on every round; on the audit
      host (systemd 262, 2 cores, 658 `.service` files) `ListUnitFiles`
      cost ~1.4–1.8 s of PID1 CPU while `ListUnits` costs ~14 ms. Services
      refreshed every 5 s (~40–50 % total CPU in spikes) and the dashboard
      attention round called the same method every 30 s and on entry (the
      ~50 % spike when opening the dashboard); the Processes screen made no
      systemd call in a 20 s measurement, so a spike seen there was the tail
      of the last Services/attention round or another host process. Delivered
      in v0.14.2: `collectors.UnitCache` refreshes `ListUnits` every
      round and caches `ListUnitFiles` for 5 min (single-flight, last-good on
      error), and the attention panel reads `LoadedUnits` only. Verified on the
      audit host: 60 s on Services moved PID1 by at most 1 tick (0.01 s) and a
      30 s dashboard attention round moved it by 0 ticks after the one-time
      warm-up, while the ENABLED column still populated. `ListUnitFilesByPatterns` with `*.service` still costs
      ~0.8–1.1 s, so filtering alone was not enough. **architecture** §3/§5;
      §3 known-limitations row updated. Shipped in v0.14.2.
- **P4 — Real portability** — cancelled 2026-12-01 (not planned). The
      maintainer accepts the current scope: systemd hosts with glibc 2.34+.
      A static/musl build conflicts with `sdjournal`'s runtime `dlopen`:
      static musl cannot dynamically load a library, and a static glibc
      binary aborts on a host with an older glibc. Non-systemd hosts lack
      the Services and journal surface the product is built around, so
      broadening the OS matrix would not make the result useful. Revisit
      only by explicit maintainer decision.
- [x] **P5 — Repository and CI trust** (CI/docs): `go test -race`,
      `govulncheck`, published coverage, `SECURITY.md`, issue/PR
      templates, and dependency updates. Delivered in two slices (#113):
      `SECURITY.md` plus Dependabot for Go modules and Actions, with
      dependency alerts, security updates and private vulnerability
      reporting enabled on the repository (PR #114); then the race
      detector in CI, the wall-clock rate test replaced by an injected
      clock, a weekly non-blocking `govulncheck`, and the coverage profile
      published as a workflow artifact (PR #116). Issue and PR templates stay
      deferred until the first external contributor; coverage gates and
      Codecov were rejected on purpose.
- [x] **P6 — Optional polish** (planned slices shipped through v0.18.0;
      slice order fixed 2026-12-04). Each slice became a GitHub Issue before
      implementation. AUR publication stays blocked until registrations
      reopen (§3) and was not part of this queue.
  - [x] **P6.1 — Theme presets** (UI/config): add built-in palettes beyond
        `dark` and `light`, extend the config enum and the
        README/ARCHITECTURE theme docs, and generalize the palette contrast
        tests to every preset. Expose the presets from the command palette
        at runtime (session-local, never writing the config file). Keep
        presets integrated, not arbitrary YAML colors, so WCAG contrast
        stays testable. Shipped in v0.16.0
        ([#121](https://github.com/felipecastillo-b/serverctl/issues/121),
        [#122](https://github.com/felipecastillo-b/serverctl/pull/122)).
  - [x] **P6.2 — `--demo` fixtures plus `vhs`** (docs/UI): make the
        screenshots reproducible. The `vhs` tape shipped in P1
        (`docs/demo.tape`) but records live host data; the gap is
        deterministic data. Shipped in v0.17.0. Split into:
    - [x] **P6.2a — Deterministic demo data**: curated fixtures and fake
          ports for services, journal, storage, sessions, attempts and
          containers; decouple Dashboard/Processes from concrete
          `collectors.System` so demo data can be injected; add `--demo`
          and an end-to-end golden test. Do not embed
          `internal/collectors/testdata` as-is: it is test-only and
          contains a symlink. Shipped in v0.17.0
          ([#124](https://github.com/felipecastillo-b/serverctl/issues/124),
          [#125](https://github.com/felipecastillo-b/serverctl/pull/125),
          [#126](https://github.com/felipecastillo-b/serverctl/pull/126)).
    - [x] **P6.2b — Tape and assets**: record `docs/demo.tape` against
          `--demo`, regenerate the hero GIF and PNGs, and update
          `docs/README.md`. Shipped in v0.17.0
          ([#127](https://github.com/felipecastillo-b/serverctl/issues/127),
          [#128](https://github.com/felipecastillo-b/serverctl/pull/128)).
  - [x] **P6.3 — Copy/export** (UI): copy the rendered detail or the
        selected log entry. Use OSC52 through the existing `termenv.Copy`
        (no new dependency), inject the copier for tests, add transient
        "copied" feedback, and document the terminal/tmux support caveat.
        A file export is a follow-up only if OSC52 proves insufficient in
        practice. One PR-sized slice. Shipped in v0.18.0
        ([#130](https://github.com/felipecastillo-b/serverctl/issues/130),
        [#131](https://github.com/felipecastillo-b/serverctl/pull/131)).

### Engineering quality (threaded through milestones)

- [x] Golden-render tests for the stable screens and overlays; direct tests for
      `core` contracts, the `cmd` entrypoint, `help` and `sidebar`.
- [ ] Replace the table row-hit-test render echo when `bubbles/table` exposes
      its viewport window offsets (upstream-blocked).
- [x] Golden tests for the time-dependent Dashboard/Processes screens once
      clocks are injectable. The demo sources and injected clock now freeze
      both screens end to end; live instances still vary by design.
- [x] Stabilize the wall-clock `TestNetworkRatesRefreshThroughTracker` with an
      injectable clock. The Network screen now takes a `now` function (the
      `UnitCache` and Containers pattern), so the rate window is exact and the
      suite is stable under `-race`.

## 5. Out of scope

Same non-goals as ARCHITECTURE.md §11 — revisit only by explicit maintainer
decision:

- No database or persistence layer.
- No WebUI or remote API.
- No multi-server management.
- No historical metrics beyond live views.
- No pending package updates (they need elevated tooling or extra
  dependencies).

## 6. Release runbook

1. Merge PRs to `main` with CI green.
2. Verify the merge commit locally (`go build ./...`, `go vet ./...`,
   `go test ./...`).
3. `git tag -a vX.Y.Z -m "serverctl vX.Y.Z — summary"` and
   `git push origin vX.Y.Z`.
4. `release.yml` builds amd64/arm64 and publishes the GitHub release
   automatically.
5. Post-release: update README status and PKGBUILD when applicable.
