# Docs assets

The README hero GIF and screenshots are recorded from the live TUI with
[VHS](https://github.com/charmbracelet/vhs). They are not mockups: the numbers
are whatever the recording host reports.

## Files

| File | Contents |
|------|----------|
| `assets/demo.gif` | The README hero: dashboard, processes, services, storage, the command palette and network |
| `assets/dashboard.png` | Dashboard |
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

Record with a neutral identity. The header shows `user@host`, so the plain
`vhs docs/demo.tape` would publish the recording account and machine name.
Instead run the tape under a private user+mount namespace, with `USER` set and
a bind-mounted fake `/proc/sys/kernel/hostname`; the header then reads
`demo@serverctl-demo`:

```bash
echo serverctl-demo > /tmp/serverctl-demo-hostname
USER=demo unshare -Ur -um sh -c \
  'mount --bind /tmp/serverctl-demo-hostname /proc/sys/kernel/hostname && vhs docs/demo.tape'
```

This needs unprivileged user namespaces (the default on Arch). Running the tape
without the wrapper still works, but it exposes your real `user@host` in every
still and in the GIF.

Run the tape from the repository root: it launches
`./bin/serverctl -config docs/demo-config.yaml` and writes the GIF and the PNGs
into `docs/assets/`. `demo-config.yaml` pins the dark theme and the built-in
cadences so the layout does not depend on the recording host's user config.

The tape hides the shell prompt and the slow first systemd query, and filters
the process list to root-owned processes so the stills do not expose the
recording user's account name in the table. The data is still host-specific:
the dashboard shows the recording machine's CPU, memory, kernel and sensors.
Retake the assets on a quiet host for a calmer hero.
