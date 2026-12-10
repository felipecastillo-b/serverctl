# Troubleshooting and compatibility

serverctl is a single-host TUI for Linux with systemd, run as a regular user.
This page collects the known failures and limits that are not bugs: the first
action for each, and the cases that are deliberately unsupported. If a screen
is empty or an action fails, start here before opening an issue.

## Start with `serverctl doctor`

`serverctl doctor` is a read-only diagnostic: it checks systemd/D-Bus, journal
access, Docker/Podman sockets, hardware sensors, package-manager detection, the
config file, terminal clipboard support and the Linux/glibc floor. Every line
is PASS, WARN or FAIL with the exact next command, and the command exits
non-zero on FAIL, so its output is safe to paste into a bug report. The report
ends with the link to this page.

Install-time failures (musl, glibc < 2.34, `PATH`, checksum) are covered in
[installation.md](installation.md#troubleshooting).

## Service actions over SSH fail (polkit)

**Symptom.** Starting, stopping or restarting a unit shows a warning that
polkit requires interactive authentication, with the equivalent
`sudo systemctl <verb> <unit>` command, or fails with
`needs privileges — allow via a polkit rule or an active local session` / a
raw D-Bus error mentioning interactive authentication.

**Cause.** Unit mutations go through the system D-Bus, where polkit decides
whether the caller may run `org.freedesktop.systemd1.manage-units`. An SSH
session is not an "active local" session, and serverctl deliberately ships no
polkit authentication agent and never handles passwords (ARCHITECTURE.md §7).
Before dispatch, serverctl performs the same polkit check read-only; when the
action needs interactive authentication, the warning gives the reason and the
exact command. The warning is advisory: `y` still tries the action.

**First action.** Press `c` in the warning modal to copy the exact command, or
use it directly:

```bash
sudo systemctl restart <unit>   # or: start/stop <unit>
```

To let serverctl perform actions over SSH, grant the right explicitly. Create
`/etc/polkit-1/rules.d/49-serverctl.rules` as root:

```javascript
// Allow members of the "serverctl" group to manage systemd units.
polkit.addRule(function (action, subject) {
    if (subject.isInGroup("serverctl") &&
        action.id == "org.freedesktop.systemd1.manage-units") {
        return polkit.Result.YES;
    }
});
```

Then create the group if needed, add your user and start a new session:

```bash
sudo groupadd serverctl
sudo usermod -aG serverctl "$USER"
```

Group membership applies to new sessions; log out and back in (or reconnect
over SSH). Keep the group small: the rule grants every unit mutation, not only
the ones serverctl confirms. Reads and the rest of the TUI never need this.

## The journal screen is empty or partial

**Symptom.** The Logs screen shows no entries, or `serverctl doctor` reports
`journal tail returned no entries (empty journal or missing permissions)`.

**Cause.** The user can open the journal but not read the entries it needs.
Visibility is controlled by groups, and serverctl does not escalate.

**First action.** On most distributions the `systemd-journal` group is the
grant; some use `adm` instead:

```bash
sudo usermod -aG systemd-journal "$USER"   # or: sudo usermod -aG adm "$USER"
```

Log out and back in so the new session picks up the membership, then verify
with `journalctl -n 5`. An empty journal is also possible on a freshly booted
or volatile-journal host; check `journalctl --disk-usage` before assuming a
permission problem.

## The Containers screen is empty

**Symptom.** The Containers screen is empty, or `serverctl doctor` reports a
socket that `exists but is not accessible: permission denied`.

**Supported setup.** serverctl reads a local Docker-compatible unix socket. It
does not connect to remote daemons, and it never starts, stops, removes or
execs containers. The candidates, first match wins, are:

1. `$XDG_RUNTIME_DIR/podman/podman.sock`
2. `$XDG_RUNTIME_DIR/docker.sock`
3. `/run/user/<uid>/podman/podman.sock`
4. `/run/user/<uid>/docker.sock`
5. `/run/podman/podman.sock`
6. `/var/run/docker.sock`

`CONTAINER_HOST` or `DOCKER_HOST` overrides the list; only `unix:///path` or an
absolute path is accepted. A `tcp://` or `ssh://` endpoint is rejected on
purpose, not silently ignored.

**First action.** For rootless Podman, start the user socket (no sudo):

```bash
systemctl --user enable --now podman.socket
```

For rootless Docker, start the user service created by the rootless installer:

```bash
systemctl --user start docker
```

For a system-wide Docker socket, add your user to the `docker` group and start
a new session:

```bash
sudo usermod -aG docker "$USER"
```

The `docker` group is root-equivalent; prefer rootless Podman when you can. If
no socket exists, the screen stays empty by design and the rest of the app is
unaffected.

## `y` copy does not reach the clipboard (OSC52 and tmux)

**Symptom.** `y` shows the transient `copied` note but nothing arrives in the
clipboard, especially inside tmux or over SSH.

**Cause.** serverctl sends the text with OSC52 directly to the terminal. The
note means the sequence was emitted, not that the terminal accepted it. tmux
must allow clipboard passthrough, and some terminals disable OSC52 entirely.

**First action.** Inside tmux, turn passthrough on and reload the config:

```tmux
set -g set-clipboard on
```

```bash
tmux source-file ~/.tmux.conf
```

Over SSH the sequence has to survive the terminal chain: the local terminal
must support OSC52 and the remote side must emit it. `serverctl doctor` warns
when `TERM` is unset or `dumb`, and when tmux reports `set-clipboard off`.

If serverctl runs on the same machine as your desktop session, opt into a
local clipboard tool instead:

```yaml
clipboard_fallback: auto   # auto | wl-copy | xclip | xsel; empty/osc52 = OSC52 only
```

`auto` tries each tool found in the order `wl-copy`, `xclip`, `xsel` until one
succeeds; the text goes to the tool on stdin, and when every candidate is
missing or fails serverctl still emits OSC52. Two limits matter:

- The fallback runs on the machine where serverctl runs. Over SSH to a
  headless server it writes to the server's clipboard, not your laptop's, so
  it cannot repair a broken OSC52 path there; fix the terminal or tmux side.
- The configured tool is resolved from `PATH` and executed with your
  privileges. Enable the fallback only on hosts you trust. X11 clipboard
  contents are readable by other local GUI clients, and clipboard managers
  may persist a history on disk.

## Theme and terminal compatibility

The built-in themes (dark, light, dracula, nord, gruvbox, catppuccin,
solarized, tokyo-night and high-contrast) are selected with the `theme` config
key or from the command palette. They assume a color-capable ANSI terminal.
The high-contrast preset targets a black terminal background: serverctl does
not paint the screen background, so its contrast targets hold only when the
terminal's own background matches.

A non-empty `NO_COLOR` (or `CLICOLOR=0`) is honored: serverctl renders with a
colorless palette and emits no color sequences, while keeping bold and reverse
video. Those non-color attributes keep the UI legible: the header bar and
sidebar selection reverse, and the table cursor row, log selection and palette
row reverse as well. The color presets are hidden from the command palette
because they would reintroduce color. `--ascii`/low-unicode mode is not
planned. If `TERM` is unset or `dumb`, export a real terminfo name:

```bash
export TERM=xterm-256color
```

## Platform floor and distribution support

- **Linux with systemd.** `/run/systemd/system` must exist and the system
  D-Bus must be reachable; serverctl reads units and the journal through them.
  Non-systemd hosts are unsupported, not "degraded". The doctor check names the
  exact failure.
- **glibc 2.34+.** Released binaries are dynamically linked. Debian 12+,
  Ubuntu 22.04+ and current Fedora meet this; musl/Alpine does not. A
  static/musl build is not planned.
- **Source builds** need Go 1.26.11+ (the `go.mod` minimum) and the systemd
  headers: `systemd-libs` on Arch, `libsystemd-dev` on Debian/Ubuntu.
- **Verified platform.** Arch Linux is the verified daily-use platform. The
  dpkg and rpm package-count adapters are fixture-tested; there is no live
  Debian/RHEL host in CI yet.
- **Arch Linux / AUR.** The AUR package is not published: registrations are
  disabled and `packaging/aur/PKGBUILD` is parked, frozen at v0.2.0 metadata,
  with a deliberately invalid checksum. `makepkg` is not a supported install
  path. Use the installer or the release tarball
  ([installation.md](installation.md)).
- **Packages.** The `.deb` and `.rpm` files are unsigned release assets, not
  apt/dnf repositories. There are no automatic updates; download and install
  the next release the same way.

## Known limitations and what to do

The [roadmap known-limitations table](../ROADMAP.md#3-known-limitations) is the
authoritative, versioned list. This table gives the first action or the
explicit "not supported" statement for each area.

| Area | Limitation | First action / status |
|------|------------|-----------------------|
| Services | Unit mutations over SSH usually fail (polkit) | Grant the polkit rule above or use `sudo systemctl` |
| Logs | Journal visibility depends on groups | Join `systemd-journal` (or `adm`) and re-login |
| Containers | Local Docker/Podman socket only; no lifecycle actions or detail views | Start the local socket; use `docker`/`podman` for actions |
| Clipboard | OSC52 may be dropped by the terminal or tmux | `set -g set-clipboard on`; optional local `clipboard_fallback` (`wl-copy`/`xclip`/`xsel`) |
| Terminal | No low-unicode/ASCII mode | Not planned; `NO_COLOR` is supported and keeps reverse-video selection cues |
| Sensors | Temperature only; chips outside the tier table render sorted last | Extend the tier table as hardware appears |
| Sensors | No fan/voltage/current readings | Not planned; use vendor tooling |
| SMART | Needs root or `CAP_SYS_RAWIO` | Out of scope; run `smartctl` manually |
| Packages | Installed count only; no pending updates or package actions | By design; use `pacman`/`apt`/`dnf` |
| Access | wtmp fallback rows are successful logins but cannot prove the protocol was SSH | By design; cross-check the journal/auth log |
| Attention | Counts failed `.service` units only | By design; failed mounts, sockets and timers are not counted |
| Attention | Failed SSH attempts are a lower bound (200-entry collector window) | By design on very busy hosts |
| Cadence | Collector chains pause while their screen is inactive | By design for now; open the screen to refresh |
| Keybindings | Table/viewport navigation keys are built-in; `screen_keys` covers actions only | By design; see ARCHITECTURE.md §6 |
| Delivery | AUR publication blocked | Use the installer or tarball |
| Delivery | glibc 2.34+ floor, no static build | Upgrade the distro; musl is unsupported |
| Delivery | Unsigned packages, no repositories, no auto-updates | Verify checksums; reinstall to update |

## Reporting a bug

Run `serverctl doctor`, copy its full output, and include the distribution,
kernel (`uname -r`), serverctl version (`serverctl --version`) and the exact
steps that triggered the problem. The report is plain text with no ANSI
escapes or timestamps.
