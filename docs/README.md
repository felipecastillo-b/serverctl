# Docs assets

The README hero GIF and screenshots are recorded from the deterministic
`--demo` mode with [VHS](https://github.com/charmbracelet/vhs). The fixtures are
curated and host-independent: the captures contain no recording-machine
hostname, processes, addresses or filesystem data, and demo actions never touch
the system or the audit log.

## Files

| File | Contents |
|------|----------|
| `assets/demo.gif` | The README hero: dashboard, processes, services, storage, the command palette and network |
| `assets/dashboard.png` | Dashboard with the attention panel |
| `assets/processes.png` | Processes, sorted by CPU with populated percentages |
| `assets/services.png` | systemd services |
| `assets/storage.png` | Mounts and filesystem usage |
| `assets/network.png` | Network interfaces |
| `demo.tape` | VHS recording script that writes the GIF and the PNGs |
| `demo-config.yaml` | Pinned theme and cadences used by the recording |

## Regenerate

Prerequisites: `vhs` with `ttyd` and `ffmpeg` on `PATH`, Go 1.26.11+, and the
systemd headers (the app builds with cgo). On Arch:

```bash
sudo pacman -S vhs   # pulls ttyd and ffmpeg
make build
```

Record with demo mode, which uses a fixed `demo@serverctl-demo` identity and
curated fixtures for every screen:

```bash
vhs docs/demo.tape
```

Run the tape from the repository root: it launches
`./bin/serverctl --demo -config docs/demo-config.yaml` and writes the GIF and
the PNGs into `docs/assets/`. `demo-config.yaml` pins the dark theme and the
built-in cadences so the layout does not depend on the recording host's user
config. Demo mode also fixes the data clock, so timestamps and relative ages
are stable across recordings.

The recording is deterministic in content and layout, not byte-identical
across VHS/ffmpeg versions or font rendering stacks. If the assets look stale
after a UI change, re-run the tape and review the diff visually.
