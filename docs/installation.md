# Installation

serverctl runs on Linux with systemd. Released binaries are dynamically linked
and require **glibc 2.34+**; musl/Alpine is not supported. Pick one method.

## One-line installer (recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh | sh
```

The installer:

- resolves the latest GitHub release, or the tag passed to `--version`;
- downloads the amd64/arm64 tarball and the release `checksums.txt`;
- verifies the SHA-256 checksum;
- installs to `~/.local/bin` by default and **never calls sudo**;
- fails with a clear message on musl, glibc < 2.34, unsupported OS/arch or an
  unwritable target directory.

Options:

| Flag | Effect |
|------|--------|
| `--dir DIR` | install into `DIR` instead of `~/.local/bin` |
| `--version TAG` | install a specific release, for example `v0.19.0` |
| `-h`, `--help` | show the options |

If `~/.local/bin` is not on your `PATH`, add it to your shell profile:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

### Read it first

The installer is a shell script. If you prefer to inspect it:

```bash
curl -fsSLO https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh
less install.sh
sh install.sh
```

For a pinned installer, replace `main` with the release tag. The checksum
verifies the download against the release `checksums.txt`; it catches corruption
but does not prove who published the release. There are no GPG signatures yet.

## Manual download

```bash
version=v0.19.0          # replace with the release tag
arch=amd64               # or arm64
asset="serverctl_${version#v}_linux_${arch}.tar.gz"
base="https://github.com/felipecastillo-b/serverctl/releases/download/$version"

curl -fsSLO "$base/$asset"
curl -fsSLO "$base/checksums.txt"
grep "  $asset\$" checksums.txt | sha256sum -c -
tar -xzf "$asset"
install -m 0755 serverctl "$HOME/.local/bin/serverctl"
```

The filtered `sha256sum` checks only the tarball you downloaded; the checksum
file also lists the other architecture.

## Debian and Ubuntu

```bash
# Download the .deb for your architecture from the release page, then:
sudo apt install ./serverctl_<version>_amd64.deb
serverctl --version
```

Use the `_arm64.deb` asset on arm64. Uninstall with `sudo apt remove serverctl`.

The package is a release asset, not an apt repository: it is unsigned and does
not update automatically. Download the next asset to upgrade.

## Fedora

```bash
# Download the .rpm for your architecture from the release page, then:
sudo dnf install ./serverctl-<version>-1.x86_64.rpm
serverctl --version
```

Use the `...aarch64.rpm` asset on aarch64. Uninstall with
`sudo dnf remove serverctl`.

`dnf` warns that OpenPGP checks were skipped for a command-line package; that is
expected until releases are signed. The package is a release asset, not a dnf
repository, and does not update automatically.

## Arch Linux

The AUR package is not published: AUR registrations are disabled and the
`packaging/aur/PKGBUILD` is parked, frozen at v0.2.0 metadata. `makepkg` is not
a supported path because the parked PKGBUILD deliberately carries an invalid
checksum. Use the one-line installer or the manual tarball instead.

## From source

```bash
git clone https://github.com/felipecastillo-b/serverctl.git
cd serverctl
make build
```

Requires Go 1.26.11+ and the systemd headers: `systemd-libs` on Arch,
`libsystemd-dev` on Debian/Ubuntu. The `go` directive in `go.mod` is a hard
minimum: with `GOTOOLCHAIN=local` or an offline build, install that toolchain
explicitly. The binary lands in `bin/serverctl`.

## Updates and uninstall

- **Installer:** re-run the same command; it replaces the binary.
- **Packages:** download the new release asset and install it again.
- **Source:** `git pull` and `make build`.

Uninstall by removing the binary:

```bash
rm ~/.local/bin/serverctl           # installer
sudo apt remove serverctl           # deb
sudo dnf remove serverctl           # rpm
```

The config file (`~/.config/serverctl/config.yaml`) and the audit log
(`~/.local/state/serverctl/audit.log`) are local state and are not removed by
the installer or the packages.

## Troubleshooting

This table is install-time only. Runtime failures — polkit over SSH, journal
visibility, container sockets, clipboard and the platform floor — are covered
in [troubleshooting.md](troubleshooting.md).

| Symptom | Cause and fix |
|---------|---------------|
| `musl libc detected` | Alpine/musl is unsupported; use a glibc distribution. |
| `glibc <x> is too old` | The release needs glibc 2.34+ (Debian 12+, Ubuntu 22.04+). |
| `command not found: serverctl` | Add the install directory to `PATH`. |
| `libsystemd` or journal errors | The journal screen needs libsystemd at runtime; any systemd host ships it. |
| A screen is empty or an action fails | Run `serverctl doctor` for read-only PASS/WARN/FAIL diagnostics with the exact fix. |
