# serverctl Roadmap

**Current release: [v0.18.0](https://github.com/felipecastillo-b/serverctl/releases/tag/v0.18.0) (2026-12-06).**

serverctl is a local-first, single-binary TUI for Linux server administration
and monitoring over SSH. Every milestone through v0.18.0 is shipped; per-release
details live in [GitHub Releases](https://github.com/felipecastillo-b/serverctl/releases).
This document stays forward-looking: the active queue is **A — adoption and
first users**, followed by **B — product depth** and **C — quality and
robustness** once A is complete.

## 1. How we work

- Every change: GitHub Issue → feature branch → Pull Request (English titles
  and descriptions, `Closes #N`).
- Commit messages follow Conventional Commits.
- PRs are review-sized, around ≤ 400 changed lines; larger work is split into
  stacked PRs.
- All code and documentation are MIT licensed.
- The active queue is §4 (A). B and C are reference queues: do not start them
  until A is complete or the maintainer reprioritizes explicitly. Each A item
  becomes a GitHub Issue before implementation.

### Release policy (0.x)

- Bug-fix-only batches tag patch releases: `v0.18.1`, `v0.18.2`, ...
- The first new feature or visible change bumps MINOR: `v0.19.0`.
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

**v0.18.0** ships the full single-host surface: Dashboard, Processes, Services,
Logs, Storage, Network, Packages, Users and Containers, under a command palette,
five themes, a screen stack with detail views, keyboard/mouse parity, guarded
actions with confirmation and audit, deterministic `--demo` data, and OSC52
copy.

Packaging is still early: prebuilt amd64/arm64 tarballs and checksums on GitHub
Releases; there are no distro packages yet, and AUR publication is blocked (§3).
The engineering baseline is green: build, vet, lint, tests, race detector and
coverage run in CI, and the suite is at 87.6% statement coverage. Per-release
history lives in GitHub Releases, not here.

## 3. Known limitations

Tracked, not forgotten. New field findings join this table and get a GitHub
issue labeled `bug`.

| Area | Limitation / deferred item | Status |
|------|---------------------------|--------|
| Sensors | Temperature-only; chips outside the tier table still render, sorted last (extend the table as hardware appears) | by design |
| Sensors | No fan/voltage/current readings yet | not planned |
| SMART | SMART reads require root or `CAP_SYS_RAWIO`; no unprivileged path is in scope | out of scope |
| Services | Unit mutations over SSH usually fail: polkit treats SSH sessions as non-local and there is no auth agent | open; §6/B7 covers the preflight warning |
| Logs | Journal visibility depends on the user's groups | environment |
| Cadence | Self-ticked collector chains pause while their screen is inactive | by design (for now) |
| Packages | Count only (no per-package listing); pending updates are out of scope (they need elevated tooling or extra dependencies) | by design |
| Packages | dpkg/rpm adapters are fixture-tested only; no live Debian/RHEL host in the loop | environment; §7/C2 covers container integration tests |
| Access | wtmp fallback rows are successful remote logins only; they cannot prove the service was SSH | by design |
| Containers | Local Docker-compatible unix socket only; lifecycle actions, remote daemons and detail views are out of scope | by design |
| Attention | Counts failed `.service` units only, matching the Services screen; failed mounts, sockets and timers are not surfaced | by design; §6/B1-B2 expand this |
| Attention | Failed SSH attempts are bounded by the Users collector's 200-entry window, so the panel count is a lower bound on a very busy host | by design |
| Keybindings | Table and viewport navigation keys (arrows, pgup/pgdown, home/end, half-page) are built-in; `screen_keys` covers action bindings only | by design |
| Delivery | AUR publication blocked: registrations are disabled on the site; the parked PKGBUILD is a placeholder and must be refreshed before publication | blocked |
| Delivery | Released binaries are dynamically linked and require glibc 2.34+; the static/musl proposal was cancelled and the floor is accepted | by design |
| Delivery | `.deb`/`.rpm` are unsigned release assets, not apt/dnf repositories; there are no automatic updates and no GPG signatures yet | by design |

## 4. Next queue: A — Adoption and first users

A is the only active queue. Order matters: A1–A5 are launch blockers; A6 runs
in parallel from day one; A7–A8 are post-launch polish unless there is spare
capacity before launch. Each item becomes a GitHub Issue before implementation.

**Start order:** A1 → A2 → A3 → A4 → A5, with A6 in parallel. A7 and A8 follow
the first user feedback.

**Tracking issues:** A1 [#133](https://github.com/felipecastillo-b/serverctl/issues/133),
A2 [#134](https://github.com/felipecastillo-b/serverctl/issues/134),
A3 [#135](https://github.com/felipecastillo-b/serverctl/issues/135),
A4 [#136](https://github.com/felipecastillo-b/serverctl/issues/136),
A5 [#137](https://github.com/felipecastillo-b/serverctl/issues/137),
A6 [#138](https://github.com/felipecastillo-b/serverctl/issues/138),
A7 [#139](https://github.com/felipecastillo-b/serverctl/issues/139),
A8 [#140](https://github.com/felipecastillo-b/serverctl/issues/140).

### A1 — One-line install and native packages (start here)

**Type:** distribution · **Impact:** critical · **Effort:** M

Today the only install paths are a prebuilt tarball or a source build with Go
and the systemd headers. That is the largest drop-off between “interesting” and
“running”. Make the first install a single command and put the binary in the
package managers users already have.

Scope:

- `install.sh`: checksum verification, `--dir`, `--version`, no sudo by default,
  a clear `curl | sh` caveat, a documented manual-download alternative, and
  explicit failures for musl, glibc < 2.34 and unsupported OS/arch.
- Build and attach `.deb` and `.rpm` packages (amd64/arm64) to GitHub Releases
  with GoReleaser nfpm; verify them on current Debian/Ubuntu and Fedora.
- Exercise `install.sh` and the tarball path in CI; cover the fresh-VPS and Arch
  checks in the release checklist.
- Update the README install matrix and the release workflow.

Deliberately out of A1 (solo-maintainer slice): AUR publication stays blocked and
the PKGBUILD stays parked; Nix flake, Homebrew tap and Fedora COPR are deferred;
GPG signing, apt/dnf repositories and auto-updates are C3 supply-chain work.

Done when: a fresh VPS installs with one documented command; every published
method is exercised in CI or a release checklist; the install matrix matches
reality.

### A2 — `serverctl doctor`

**Type:** feature/UX · **Impact:** high · **Effort:** M

First-run failures are predictable: systemd D-Bus, journal groups, Docker/Podman
socket permissions, hwmon sensors, package manager detection and clipboard
support. Each one currently becomes a support conversation.

Scope:

- `serverctl doctor` (or `--doctor` if a subcommand is not worth the parser
  change): PASS/WARN/FAIL lines with the exact fix; no writes; non-zero exit on
  FAIL.
- Cover systemd/D-Bus, journal read access, Docker/Podman socket, sensors,
  package manager, config path/permissions, version/glibc and OSC52/tmux.
- Tests inject each failure; README troubleshooting links to it.

Done when: it runs on a clean VPS and on the audit host and explains every
failure without guessing.

### A3 — README, positioning and discovery

**Type:** docs/discovery · **Impact:** high · **Effort:** S

The repo does not answer “who is this for?” in the first screen. The current
“Why serverctl?” table is good but compares mostly to non-direct substitutes;
add Glances and systemctl-tui and state what serverctl is not.

Scope:

- Headline and first paragraph: single-host terminal admin, no browser/daemon,
  read-only by default, guarded actions.
- “Who it is for / who it is not for” section.
- Comparison table: btop, Glances, Cockpit, systemctl-tui; “choose X if…”.
- GitHub description, topics (`systemd`, `sysadmin`, `ssh`,
  `server-management`, `homelab`, `selfhosted`, `bubbletea`,
  `cockpit-alternative`) and social preview.
- “What serverctl is not” section (no multi-host, history, web UI or package
  updates).

Done when: a visitor understands the product, the audience and the install path
in under 15 seconds.

### A4 — Demo and comparison content

**Type:** content · **Impact:** high · **Effort:** S/M

Terminal tools are sold by a short demo, not a feature list. The current hero GIF
is good but shows screens, not a workflow.

Scope:

- Record a 60-second VHS demo: SSH → attention panel → restart a failed unit
  with confirmation → inspect logs → copy a detail.
- Add a comparison page under `docs/` with the honest “choose X if…” table.
- Put the demo and a one-paragraph summary in the release notes.

Done when: the README hero shows the product’s core loop and the comparison page
is linked from the README.

### A5 — Troubleshooting and compatibility docs

**Type:** docs/support · **Impact:** medium · **Effort:** S

Known limitations are support tickets waiting to happen. Document them once,
next to the fix.

Scope:

- Polkit/SSH unit-mutation failures and the `systemctl` workaround.
- Journal visibility by group; Docker/Podman socket permissions.
- OSC52/tmux clipboard caveat; `NO_COLOR`/ASCII if A8 lands.
- glibc 2.34+ floor, systemd requirement and AUR status.

Done when: `docs/troubleshooting.md` exists, is linked from README and doctor,
and every known limitation has a first action.

### A6 — Quick fixes and repository hygiene (parallel)

**Type:** fixes/quality · **Impact:** medium · **Effort:** S

Small papercuts that make the repo look less finished than it is.

Scope:

- Resolve the parked PKGBUILD contradiction: refresh its metadata to the
  current release with the deliberately invalid checksum, or document that it
  is frozen until AUR reopens. Do not leave the ROADMAP claim out of sync.
- Bump `golang.org/x/sys` to ≥ v0.44 (GO-2026-5024 is Windows-only and not
  reachable on Linux, but the dependency graph should be clean).
- Merge the next Dependabot patch/minor group; `bubbles` v1.0.1 does not
  unblock the parked table item (§8).
- Prune merged local/remote branches; review any remaining backup branches before
  deleting.
- Add a regression test for the duplicate-row case in the table hit-test; do
  not replace the upstream-blocked design (§8).
- Add commit/build date/Go version to `--version`.

Done when: CI is green, the repo has no stale branch noise, and the
duplicate-row case is pinned by a test.

### A7 — Copy selected table row and clipboard fallback

**Type:** feature/UX · **Impact:** medium · **Effort:** S/M

`y` currently copies details and log entries; users expect it to copy the
selected table row too. OSC52 also fails in some terminals and tmux setups.

Scope:

- `y` on the selected row of every table, with the same transient feedback.
- Optional clipboard fallback (`wl-copy`, `xclip`, `xsel`) behind config; no
  new Go dependency; keep the injected copier for tests.
- Document the fallback and the security tradeoff.

Done when: row copy works on all table screens; the fallback is opt-in and
tested.

### A8 — Themes and accessibility

**Type:** feature/polish · **Impact:** medium · **Effort:** S

TUI users care about themes and limited terminals. The five presets are a good
base; three more and a no-color path broaden the audience.

Scope:

- Catppuccin, Solarized and Tokyo Night presets with contrast tests.
- `NO_COLOR`, `--ascii` / low-unicode mode and a high-contrast preset.
- Keep presets integrated (not arbitrary YAML) so WCAG contrast stays testable.

Done when: themes are selectable from config and the palette; every preset
passes the contrast tests; the docs list them.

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

## 6. Future queue: B — Product depth (after A)

B is a reference queue, not a commitment. Pick from it only after A is complete
and real user feedback says which gap hurts most. Each item still becomes an
Issue before implementation.

| ID | Item | Type | Why it matters | Effort |
|----|------|------|----------------|--------|
| B1 | systemd timers, sockets and mounts; read-only unit-file view | Feature/integration | Closes the gap with systemd specialists and the current Attention limitation | M |
| B2 | Attention expansion: failed timers/sockets/mounts, failed containers, `reboot-required`, inode threshold | Feature | Makes “open and see what is broken” the product’s hook | M |
| B3 | Storage depth: inode usage, mount options, filesystem type, basic Btrfs/ZFS/LVM (read-only) | Feature/integration | Daily disk triage beyond raw usage | M |
| B4 | Network depth: routes, DNS, CIDR addresses, read-only firewall/fail2ban status | Feature/integration | Rounds out the network screen without becoming a firewall manager | M |
| B5 | Process tree: parent/child, collapse, resource aggregation | Feature | btop parity; one of the most requested process views | M/L |
| B6 | Journal filters: unit, priority, time range, structured fields | Feature | Turns the log viewer into a real triage tool | M |
| B7 | SSH/polkit preflight: warn before an action that will fail, explain why, copy the equivalent `systemctl` command | Fix/UX | Converts a known failure into a trustworthy explanation | S/M |
| B8 | Audit viewer: show `audit.log` entries in the TUI | Feature | “Who changed what” is a real differentiator | S/M |
| B9 | Global pause/manual refresh; `config init` and `--check-config` | Feature | Better control on loaded hosts and easier onboarding | S |
| B10 | Scope decisions: container logs/stats, table export (CSV/JSON), `--json` snapshot or MCP | Feature/integration | Only after feedback; each one competes with the product’s focus | M/L |

## 7. Future queue: C — Quality and robustness (after A)

C is continuous work: pull an item when it unblocks A or B, or when a release
needs it. It is listed here so it is not forgotten.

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
5. Post-release: update README status and verify the published assets on a fresh
   VPS and on Arch (`install.sh`, `.deb`/`.rpm` install, `serverctl --version`).
   The parked PKGBUILD stays frozen until AUR registrations reopen.
