# How serverctl compares

serverctl is a local-first, single-binary TUI for one Linux host over SSH. It
puts the daily triage loop — dashboard, processes, services and journal,
storage, network, packages, sessions and containers — in one keyboard-driven
screen, with guarded and audited actions instead of raw root access.

It is not trying to win a feature checklist against every tool here. The table
below says what each one is best at, so you can pick the right tool for the job.

| Tool | Best at | Choose it if... |
|------|---------|-----------------|
| **serverctl** | Single-host terminal admin: monitoring, services, journal, storage, network, packages, sessions and containers in one TUI | You manage one Linux host over SSH and want read-only defaults with guarded, audited actions |
| **[btop](https://github.com/aristocratos/btop)** | Resource monitoring and process signals | You want the most polished resource monitor and nothing else |
| **[Glances](https://github.com/nicolargo/glances)** | Cross-platform monitoring with a web UI, client/server mode and exports | You need metrics from more than one host, a browser view or metrics export |
| **[Cockpit](https://cockpit-project.org/)** | Web-based multi-host administration, including package updates | You want a browser UI, fleet dashboards or point-and-click package management |
| **[systemctl-tui](https://github.com/rgwood/systemctl-tui)** | Focused systemd browsing, unit actions, timers and unit-file editing | You want a systemd specialist and do not need monitoring, storage or network |
| **ssh + coreutils** | The smallest possible surface | You want no TUI and no extra binary |
| **[Netdata](https://github.com/netdata/netdata) / [Grafana](https://grafana.com/)** | Historical metrics, dashboards and alerting | You need history and alerting, not live single-host triage |

## Choose serverctl if...

- You manage one Linux host at a time and want the daily triage loop in one
  screen instead of four terminals.
- You work over SSH and do not want a browser, a daemon or an agent on the
  host.
- You want read-only defaults and only explicit, confirmed, audited service and
  process actions.
- Your host runs systemd on glibc 2.34+. Arch Linux is the verified platform;
  Debian/Ubuntu and Fedora/RHEL package counts are fixture-tested.

## Choose btop if...

You want the most polished resource monitor and process view, and you do not
need services, journal, storage, network, packages or sessions in the same
screen. btop can send signals; serverctl also gates and audits service actions.

## Choose Glances if...

You need metrics from more than one host, a browser view or metrics export.
Glances needs an external store for history. serverctl has no history, no
multi-host view and no exporter.

## Choose Cockpit if...

You want a browser UI, fleet dashboards or point-and-click package management.
Cockpit's package updates depend on PackageKit. serverctl is terminal-native,
daemonless and does not install or upgrade packages.

## Choose systemctl-tui if...

You want a systemd specialist with timers, sockets, mounts and unit-file
editing. serverctl lists units and performs guarded start/stop/restart actions;
it does not edit unit files or manage timers.

## Choose ssh + coreutils if...

You want the smallest possible surface and no extra binary. serverctl is for
the moment you want the common answers in one screen with a safe way to act on
what you see.

## Choose Netdata or Grafana if...

You need historical metrics and alerting. serverctl shows live state only:
there is no retention, no history and no alerting.

## What serverctl is not

- **Not a multi-host or fleet manager.** It manages the host it runs on; there
  is no inventory, fan-out or central dashboard.
- **Not a metrics database.** It shows live state only; there is no history,
  retention or alerting.
- **Not a web UI or remote API.** It is a terminal application; there is no
  browser front end, daemon or HTTP API.
- **Not a package manager.** It counts installed packages; it does not list,
  install, upgrade or remove them.
- **Not a systemd unit editor.** It lists units and performs guarded
  start/stop/restart actions; it does not edit unit files or manage timers.

See the [README](../README.md) for the install paths and the full feature list.
