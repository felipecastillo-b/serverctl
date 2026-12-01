# Security policy

serverctl reads system state and performs a small set of privileged actions on
the local host. It runs as a regular user by default, escalates only through
PolicyKit over D-Bus, and never uses setuid, sudo wrappers or shell
interpolation. The full control list lives in
[ARCHITECTURE.md §7](ARCHITECTURE.md#7-security-model).

## Supported versions

Only the latest release receives security fixes. There are no LTS branches and
no backports to older tags: a fix ships in a new release.

| Version | Supported |
|---------|-----------|
| Latest release | Yes |
| Any earlier tag | No |

## Reporting a vulnerability

**Do not open a public issue.** Use GitHub's private vulnerability reporting:
open the repository's **Security** tab and choose **Report a vulnerability**.
That opens a private advisory visible only to the maintainer.

Please include:

- the version from `serverctl --version`, and whether it is a release binary or
  a local `go build`;
- the distribution, kernel and systemd version;
- a minimal reproduction: the exact commands, keystrokes or config that trigger
  it;
- the impact you believe it has, and what an attacker needs to already control
  (a local unprivileged account, a unit name, a journal line, a container name,
  a filesystem path, ...).

## What to expect

This is a single-maintainer project, so reports are handled on a best-effort
basis: there is no response-time SLA and no bug bounty. A report is acknowledged
when it is read, and the fix ships in the next release. You are credited in the
published advisory unless you ask otherwise.

Disclosure is coordinated: the advisory is published once a release containing
the fix is available.

## In scope

- Bypassing a confirmation gate or the action whitelist in `internal/actions`.
- Command or argument injection through a unit name, process name, container
  name, filesystem path or journal line.
- Escaping the read-only contract of the collectors.
- Privilege escalation beyond what PolicyKit already grants the calling user.
- A dependency vulnerability that serverctl actually reaches.

## Out of scope

- Anything that already requires root, membership in the `docker` group, or
  write access to the local user's own files. A system-wide Docker socket is
  root-equivalent by the daemon's own model — see
  [ARCHITECTURE.md §7](ARCHITECTURE.md#7-security-model).
- Denial of service against your own machine from your own TUI session.
- Cosmetic or rendering defects: those are ordinary bugs, not advisories.
- Limitations documented as by design in
  [ROADMAP.md §3](ROADMAP.md#3-known-limitations), for example the absence of
  SMART disk health, which would require root or `CAP_SYS_RAWIO`.

## Dependencies

Go module and GitHub Actions updates are proposed by Dependabot and reviewed
before merge. Dependabot alerts cover the dependency graph and are enabled on
this repository.
