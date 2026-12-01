# Docs assets

The README hero GIF and screenshots are recorded from the live TUI with
[VHS](https://github.com/charmbracelet/vhs). The dashboard, processes, storage
and network captures are live: the numbers are whatever the recording host
reports. The services capture (and the dashboard's failed-units row) uses a
small systemd demo fixture because the recording host's manager was
unresponsive during the capture; retake it on a healthy host for live units.

## Files

| File | Contents |
|------|----------|
| `assets/demo.gif` | The README hero: dashboard, processes, services, storage, the command palette and network |
| `assets/dashboard.png` | Dashboard with the attention panel |
| `assets/processes.png` | Processes, filtered to root-owned processes |
| `assets/services.png` | systemd services |
| `assets/storage.png` | Mounts and filesystem usage |
| `assets/network.png` | Network interfaces |
| `demo.tape` | VHS recording script that writes the GIF and the PNGs |
| `demo-config.yaml` | Pinned theme and cadences used by the recording |

## Regenerate

Prerequisites: `vhs` with `ttyd` and `ffmpeg` on `PATH`, Go 1.24+, and the
systemd headers (the app builds with cgo). On Arch:

```bash
sudo pacman -S vhs   # pulls ttyd and ffmpeg
make build
```

Record with a neutral account: the tape launches the app as `USER=demo`, so
the header reads `demo@<host>` instead of exposing the recording account, and
the process list is filtered to root-owned processes so the table's account
column stays neutral too. The hostname, like the rest of the data, is the
recording machine's; retake the assets on a quiet host for a calmer hero.

```bash
vhs docs/demo.tape
```

Run the tape from the repository root: it launches
`USER=demo ./bin/serverctl -config docs/demo-config.yaml` and writes the GIF
and the PNGs into `docs/assets/`. `demo-config.yaml` pins the dark theme and
the built-in cadences so the layout does not depend on the recording host's
user config.

The tape hides the shell prompt and the slow first systemd query. The data is
still host-specific: the dashboard shows the recording machine's CPU, memory,
kernel and sensors.
