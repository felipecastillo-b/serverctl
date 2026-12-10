# serverctl Roadmap

**Current release: [v0.23.0](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.23.0) (2026-12-10).**

serverctl is a local-first, single-binary TUI for Linux server administration
and monitoring over SSH. Every milestone through v0.23.0 is shipped; per-release
details live in [GitHub Releases](https://github.com/felipecastillo-b/serverctl/releases).
This document stays forward-looking: queue **A — adoption and first users** is
complete as of v0.23.0; **B — product depth** is the active queue, ordered in
§6; **C — quality and robustness** remains standby in §7.

## 1. How we work

- Every change: GitHub Issue → feature branch → Pull Request (English titles
  and descriptions, `Closes #N`).
- Commit messages follow Conventional Commits.
- PRs are review-sized, around ≤ 400 changed lines; larger work is split into
  stacked PRs.
- All code and documentation are MIT licensed.
- Queue A (§4) is complete. B is the active, ordered queue (§6); C remains
  standby (§7) and is pulled only when it unblocks a B item or a release needs
  it. Each new item becomes a GitHub Issue before implementation.

### Release policy (0.x)

- Bug-fix-only batches tag patch releases: `v0.18.1`, `v0.18.2`, ...
- The first new feature or visible change bumps MINOR: `v0.23.0`.
- Docs-only changes ride along with the next release and do not need a tag.
- Tags are annotated (`serverctl vX.Y.Z — summary`); the release workflow
  publishes automatically on tag push.

### Bug intake

Anything found in daily use gets a GitHub issue labeled `bug`, with machine
context (distro, kernel, hardware) and the exact command/state that triggered
it. Fixes are grouped into the next patch batch and released per the policy
above. §3 keeps the notable known limitations in one place; the authoritative
queue is GitHub issues.

## 2. Current state

**v0.23.0** ships the full single-host surface: Dashboard, Processes, Services,
Logs, Storage, Network, Packages, Users and Containers, under a command palette,
nine themes (dark, light, dracula, nord, gruvbox, catppuccin, solarized,
tokyo-night and high-contrast), a screen stack with detail views, keyboard/mouse
parity, guarded actions with confirmation and audit, deterministic `--demo` data,
`y` copy for details, log entries and every table row, an opt-in local clipboard
fallback (`clipboard_fallback`: `auto`, `wl-copy`, `xclip`, `xsel`) that keeps
OSC52 as the default, and `serverctl doctor`: read-only PASS/WARN/FAIL first-run
diagnostics for systemd/D-Bus, journal access, container sockets, sensors,
package detection, config, terminal clipboard support and the Linux/glibc
floor, each with the exact fix. `serverctl --version` reports the release,
commit, build date and Go version, so a bug report carries its own build
identity.

This release also honors `NO_COLOR` with a colorless palette and reverse-video
selection cues, and adds a high-contrast preset whose body text targets WCAG
AAA.

Distribution now starts with a checksum-verifying one-line installer, and every
release carries amd64/arm64 `.deb` and `.rpm` assets alongside the tarballs and
checksums. Packages are release assets, not apt/dnf repositories; AUR
publication remains blocked (§3). The engineering baseline is green: build, vet,
lint, tests, race detector and coverage run in CI, and the suite is at 87.9%
statement coverage. Per-release history lives in GitHub Releases, not here.

## 3. Known limitations

Tracked, not forgotten. New field findings join this table and get a GitHub
issue labeled `bug`.

| Area | Limitation / deferred item | Status |
|------|---------------------------|--------|
| Sensors | Temperature-only; chips outside the tier table still render, sorted last (extend the table as hardware appears) | by design |
| Sensors | No fan/voltage/current readings yet | not planned |
| SMART | SMART reads require root or `CAP_SYS_RAWIO`; no unprivileged path is in scope | out of scope |
| Services | Unit mutations over SSH usually fail: polkit requires interactive authentication and there is no auth agent | by design; the preflight warns and offers the equivalent `sudo systemctl` command (next release) |
| Logs | Journal visibility depends on the user's groups | environment |
| Cadence | Self-ticked collector chains pause while their screen is inactive | by design (for now) |
| Packages | Count only (no per-package listing); pending updates are out of scope (they need elevated tooling or extra dependencies) | by design |
| Packages | dpkg/rpm adapters are fixture-tested only; no live Debian/RHEL host in the loop | environment; §7/C2 covers container integration tests |
| Access | wtmp fallback rows are successful remote logins only; they cannot prove the service was SSH | by design |
| Containers | Local Docker-compatible unix socket only; lifecycle actions, remote daemons and detail views are out of scope | by design |
| Attention | Counts failed `.service` units only, matching the Services screen; failed mounts, sockets and timers are not surfaced | by design; §6/B3-B5 expand this |
| Attention | Failed SSH attempts are bounded by the Users collector's 200-entry window, so the panel count is a lower bound on a very busy host | by design |
| Keybindings | Table and viewport navigation keys (arrows, pgup/pgdown, home/end, half-page) are built-in; `screen_keys` covers action bindings only | by design |
| Terminal | No low-unicode/ASCII mode | not planned; `NO_COLOR` is supported with reverse-video selection cues |
| Delivery | AUR publication blocked: registrations are disabled on the site; the parked PKGBUILD is frozen at v0.2.0 metadata and must be refreshed before publication | blocked |
| Delivery | Released binaries are dynamically linked and require glibc 2.34+; the static/musl proposal was cancelled and the floor is accepted | by design |
| Delivery | `.deb`/`.rpm` are unsigned release assets, not apt/dnf repositories; there are no automatic updates and no GPG signatures yet | by design |

## 4. Completed queue: A — Adoption and first users

Queue A is complete. A1 shipped in v0.19.0, A2 in v0.20.0, A3–A7 in v0.22.0
and A8 in v0.23.0. B is now the active queue (§6); C remains standby.

**Tracking issues:** A8 [#140](https://github.com/felipecastillo-b/serverctl/issues/140) (closed).

### A8 — Themes and accessibility

**Shipped in v0.23.0.** · **Type:** feature/polish · **Impact:** medium · **Effort:** S

TUI users care about themes and limited terminals. The five original presets
were a good base; three more and a no-color path broaden the audience.

Scope:

- Catppuccin, Solarized and Tokyo Night presets with contrast tests.
- `NO_COLOR` and a high-contrast preset.
- Keep presets integrated (not arbitrary YAML) so WCAG contrast stays testable.

Done when: themes are selectable from config and the palette; every preset
passes the contrast tests; the docs list the presets and the `NO_COLOR`
behavior.

**Dropped:** `--ascii` / low-unicode mode was considered in #140 and dropped by
maintainer decision: the glyph sweep across every screen did not justify its
cost.

## 5. Out of scope

Same non-goals as ARCHITECTURE.md §11 — revisit only by explicit maintainer
decision:

- No database or persistence layer.
- No WebUI or remote API.
- No multi-server management.
- No historical metrics beyond live views.
- No pending package updates (they need elevated tooling or extra
  dependencies).
- No static/musl builds or non-systemd portability; the systemd + glibc 2.34+
  floor is accepted.
- No unit-file editing, package-management actions or plugin system; serverctl
  stays read-only plus guarded service and process actions.
- No telemetry or phone-home.

## 6. Active queue: B — Product depth

B is the active queue, ordered by dependency and payoff. IDs are the route
position: B1 starts first and B10 last. The order is a route, not a commitment:
each item is confirmed against real feedback before it starts, and an item
whose premise no longer holds is dropped rather than forced. Every item still
becomes a GitHub Issue before implementation, and each ships as its own
review-sized PR; an item that crosses ~400 changed lines is split into stacked
PRs.

Order rules:

- Fix trust before adding depth: an action that fails must explain itself
  before more data lands on top (B1).
- Ship the cheap control and onboarding wins before new collectors increase
  load (B2).
- Systemd and storage depth land before Attention expands, because the panel
  consumes their data (B3 and B4 feed B5).
- Triage surfaces follow the data foundation; the largest item waits for
  demand (B8).
- The conditional tail opens only with real feedback; B10 is a set of
  decisions, not a single feature.

### Default route

| ID | Item | Depends on / gate | Effort | Why here |
|----|------|-------------------|--------|----------|
| B1 | SSH/polkit preflight: warn before an action that will fail, explain why, copy the equivalent `systemctl` command | none | S/M | Turns the open Services failure into an explanation; trust before depth |
| B2 | Global pause/manual refresh; `config init` and `--check-config` | none | S | Cheap control before new collectors add load |
| B3 | systemd timers, sockets and mounts; read-only unit-file view | none; `ListUnits` already returns every unit type | M | Foundation for B5; mostly model and views |
| B4 | Storage depth: inode usage, mount options, filesystem type, basic Btrfs/ZFS/LVM (read-only) | none for inodes/options/type; filesystem extras need tools and privileges | M | Inode data feeds B5; daily disk triage |
| B5 | Attention expansion: failed timers/sockets/mounts, failed containers, `reboot-required`, inode threshold | B3 and B4; failed containers need an exit-status field | M | The “what is broken” hook, once its inputs exist |
| B6 | Journal filters: unit, priority, time range, structured fields | none | M | Turns the existing log viewer into triage |
| B7 | Network depth: routes, DNS, CIDR addresses, read-only firewall/fail2ban status | routes/DNS/CIDR need no privileges; firewall/fail2ban usually need root | M | Rounds out the network screen without becoming a firewall manager |
| B8 | Process tree: parent/child, collapse, resource aggregation | none; `PPID` is already collected | M/L | Largest item; demand-driven |
| B9 | Audit viewer: show `audit.log` entries in the TUI | readable auditd log (usually root-only) and auditd installed | S/M | Niche but real differentiator |
| B10 | Scope decisions: container logs/stats, table export (CSV/JSON), `--json` snapshot or MCP | real user feedback; split into separate decisions | M/L | Deferred by design |

Pull-ahead rule: B8 may move ahead of B6/B7 when process-tree requests dominate
feedback, and B9 may move ahead when auditd users ask for it. B5 does not move
ahead of B3/B4; it would ship against missing data.

### Scope notes

- **B1** — preflight the action with a read-only polkit
  `CheckAuthorization` instead of guessing from the environment: when polkit
  requires interactive authentication, warn before dispatch, explain why, and
  copy the equivalent `sudo systemctl <verb> <unit>` command through the
  existing copier. Start is a mutation too, not just stop/restart. The warning
  is advisory: the user can still try the action, and the post-failure hint
  remains. No agent, no password handling, no `sudo` execution. Implemented for
  the next release (#171).
- **B2** — splits into two work units: app-level pause/manual refresh (ticker
  gating) and `config init` + `--check-config` (reuse the doctor config check).
- **B3** — the collector's merge and the Services screen both filter to
  `.service` even though `ListUnits` already returns timers, sockets and
  mounts; the work is the model, merge and views, not a new collector. The
  unit-file view reads the fragment path from the cached metadata and is
  read-only: no drop-in editing and no `systemctl edit`. Slice it: listings
  first, unit-file detail second.
- **B4** — inode usage and mount options are unprivileged (`statfs`,
  `/proc/mounts`); filesystem type is already parsed. Btrfs/ZFS/LVM extras
  depend on installed tools and privileges; land them as availability-gated
  enrichment, never as the core path.
- **B5** — failed timers/sockets/mounts depend on B3; the inode threshold
  depends on B4. `reboot-required` is a file check (`/run/reboot-required` on
  the Debian family) that degrades to absent elsewhere. Failed containers need
  a collector extension: the current `Container` model carries `State` only,
  not `Status` or an exit code.
- **B6** — the journal reader already supports server-side unit matches and a
  client-side substring filter; priority, time range and structured fields need
  new journal reads and a filter UI.
- **B7** — routes, DNS and CIDR prefixes are unprivileged (`/proc/net/route`,
  resolver config, netlink); the current interface collector stores only the
  bare IP and drops the prefix. Firewall/fail2ban status usually needs root:
  show it only when readable, and never add privileges to get it.
- **B8** — `PPID` is already collected; the work is tree construction, collapse
  state, subtree aggregation and sort/filter interplay. Slice it: tree and
  collapse first, aggregation second.
- **B9** — `/var/log/audit/audit.log` is usually root-only and auditd is not
  installed everywhere. Offer the viewer only when the log is readable,
  document the restriction, and keep it out of `doctor`'s critical path.
- **B10** — a decision set, not one feature. Container logs/stats expand the
  Containers contract, table export is low-risk, `--json` needs a versioned
  schema, and MCP is a new integration surface. Decide each only with feedback;
  do not bundle them.

B9 and B10 are the conditional tail: they do not start without the named gate.
If no B10 decision survives feedback, the item closes without implementation.

## 7. Standby queue: C — Quality and robustness

C is standby: it does not run in parallel with B. Pull an item only when it
unblocks a specific B item or a release needs it; otherwise it waits until B
closes. It is listed here so it is not forgotten.

| ID | Item | Type | Why it matters | Effort |
|----|------|------|----------------|--------|
| C1 | Fuzz tests for journal, `/proc`, package-manager and config parsers | Quality | Parser crashes and malformed input are the highest-risk untested surface | M |
| C2 | Distro adapter integration tests in containers (Debian/RHEL/Arch) | Quality | dpkg/rpm are fixture-only today; this validates the portability claim | M |
| C3 | Supply chain: SBOM, cosign signatures, SLSA provenance, reproducible builds | Trust | The project already sells safety and auditability; releases should match | M |
| C4 | Benchmarks for collectors and rendering | Quality | Catch performance regressions before users feel them | S/M |
| C5 | `cmd` entrypoint coverage and large-file refactors (`network.go`, `storage.go`, `services.go`, `logs.go`) | Quality | Lowest-covered package and largest maintainability hotspots | S/M |
| C6 | Community docs: issue/PR templates, `good first issue`s, CHANGELOG, compatibility matrix | Community | Needed once the first external contributor arrives | S |

## 8. Parked / upstream-blocked

- **Replace the table row-hit-test render echo when `bubbles/table` exposes its
  viewport window offsets.** The current `tableRowAt` reconstructs the hidden
  window from rendered lines. `bubbles` v1.0.1 keeps `table/table.go`
  byte-identical to v1.0.0, and upstream v2 still keeps the offsets private; the
  open upstream PR does not add a getter. Revisit only if upstream exposes the
  API. A6 pins the duplicate-row
  edge with a regression test; do not fork the dependency for this alone.

## 9. Release runbook

1. Merge PRs to `main` with CI green.
2. Verify the merge commit locally (`go build ./...`, `go vet ./...`,
   `go test ./...`).
3. `git tag -a vX.Y.Z -m "serverctl vX.Y.Z — summary"` and
   `git push origin vX.Y.Z`.
4. `release.yml` builds amd64/arm64, attaches the `.deb`/`.rpm` assets and
   publishes the GitHub release automatically.
5. Post-release: paste the README hero GIF link and the first README paragraph
   into the release body, update README status, and verify the published assets
   on a fresh VPS and on Arch (`install.sh`, `.deb`/`.rpm` install,
   `serverctl --version`). The parked PKGBUILD stays frozen until AUR
   registrations reopen.
