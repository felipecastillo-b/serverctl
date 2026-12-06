#!/bin/sh
# serverctl one-line installer.
#
#   curl -fsSL https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh | sh
#
# The script downloads a release tarball from GitHub, verifies it against the
# release checksums.txt, and installs the binary into ~/.local/bin (or --dir).
# It never calls sudo.
#
# Security note: piping a script into a shell executes whatever the URL serves.
# If you prefer to review it first:
#
#   curl -fsSLo install.sh https://raw.githubusercontent.com/felipecastillo-b/serverctl/main/install.sh
#   less install.sh
#   sh install.sh
#
# Manual alternative without this script: download the tarball and checksums.txt
# from the release page, run `sha256sum -c checksums.txt`, unpack the tarball,
# and copy `serverctl` onto your PATH.
#
# Environment:
#   SERVERCTL_VERSION        target release tag (default: latest)
#   SERVERCTL_INSTALL_DIR    target directory (default: $HOME/.local/bin)
#   SERVERCTL_RELEASES_BASE  release download base URL (default: GitHub)
#   SERVERCTL_LATEST_URL     latest-release URL (default: GitHub)
#
# Exercised by scripts/test-install.sh.

set -eu

REPO=felipecastillo-b/serverctl
RELEASES_BASE=${SERVERCTL_RELEASES_BASE:-"https://github.com/$REPO/releases/download"}
LATEST_URL=${SERVERCTL_LATEST_URL:-"https://github.com/$REPO/releases/latest"}
INSTALL_DIR=${SERVERCTL_INSTALL_DIR:-}
VERSION=${SERVERCTL_VERSION:-}

usage() {
	cat <<'EOF'
Usage: install.sh [options]

Options:
  --dir DIR        install into DIR (default: $HOME/.local/bin)
  --version TAG    install a specific release, for example v0.18.0
  -h, --help       show this help

The installer never uses sudo. Add DIR to your PATH if it is not there yet.
The full manual download path is documented in the README.
EOF
}

die() {
	printf 'serverctl: error: %s\n' "$*" >&2
	exit 1
}

warn() {
	printf 'serverctl: warning: %s\n' "$*" >&2
}

info() {
	printf '%s\n' "$*"
}

while [ $# -gt 0 ]; do
	case $1 in
	--dir)
		[ $# -ge 2 ] || die "--dir needs a value"
		INSTALL_DIR=$2
		shift 2
		;;
	--dir=*)
		INSTALL_DIR=${1#--dir=}
		shift
		;;
	--version)
		[ $# -ge 2 ] || die "--version needs a value"
		VERSION=$2
		shift 2
		;;
	--version=*)
		VERSION=${1#--version=}
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		die "unknown argument: $1 (try --help)"
		;;
	esac
done

if [ -z "$INSTALL_DIR" ]; then
	[ -n "${HOME:-}" ] || die "HOME is not set; pass --dir"
	INSTALL_DIR=$HOME/.local/bin
fi

case $INSTALL_DIR in
/*) ;;
*) INSTALL_DIR=$(pwd)/$INSTALL_DIR ;;
esac

command -v curl >/dev/null 2>&1 || die "curl is required but was not found"
command -v tar >/dev/null 2>&1 || die "tar is required but was not found"
command -v sha256sum >/dev/null 2>&1 || die "sha256sum is required but was not found"

os=$(uname -s)
[ "$os" = Linux ] || die "serverctl runs on Linux only (detected $os)"

machine=$(uname -m)
case $machine in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "unsupported architecture: $machine (supported: x86_64, aarch64)" ;;
esac

if command -v ldd >/dev/null 2>&1; then
	libc_info=$(ldd --version 2>&1 || true)
else
	libc_info=
fi
case $libc_info in
*musl*) die "musl libc detected; serverctl requires glibc 2.34+ (Alpine is not supported)" ;;
esac
if [ -n "$libc_info" ]; then
	glibc_version=$(printf '%s\n' "$libc_info" | awk 'NR == 1 { print $NF }')
	case $glibc_version in
	[0-9]*.[0-9]*) ;;
	*)
		warn "could not detect the glibc version; serverctl needs glibc 2.34+"
		glibc_version=
		;;
	esac
	if [ -n "$glibc_version" ]; then
		awk -v have="$glibc_version" 'BEGIN {
			split(have, v, ".")
			if (v[1] < 2 || (v[1] == 2 && v[2] < 34)) exit 1
			exit 0
		}' || die "glibc $glibc_version is too old; serverctl requires glibc 2.34+"
	fi
else
	warn "could not detect libc; serverctl requires glibc 2.34+"
fi

if [ -z "$VERSION" ]; then
	resolved=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$LATEST_URL") || die "could not resolve the latest release from $LATEST_URL"
	case $resolved in
	*/tag/v*) VERSION=${resolved##*/} ;;
	*) die "could not resolve the latest release from $LATEST_URL" ;;
	esac
fi
case $VERSION in
v*) ;;
*) VERSION=v$VERSION ;;
esac

version_number=${VERSION#v}
asset="serverctl_${version_number}_linux_${arch}.tar.gz"
base="$RELEASES_BASE/$VERSION"

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/serverctl-install.XXXXXX") || die "could not create a temporary directory"
trap 'rm -rf "$tmpdir"' EXIT HUP INT TERM

info "Downloading serverctl $VERSION ($arch)..."
curl -fsSL -o "$tmpdir/$asset" "$base/$asset" || die "could not download $base/$asset"
curl -fsSL -o "$tmpdir/checksums.txt" "$base/checksums.txt" || die "could not download $base/checksums.txt"

expected=$(awk -v name="$asset" '$2 == name { print $1 }' "$tmpdir/checksums.txt")
[ -n "$expected" ] || die "checksums.txt has no entry for $asset"
actual=$(sha256sum "$tmpdir/$asset" | awk '{ print $1 }')
[ "$expected" = "$actual" ] || die "checksum mismatch for $asset"
info "Checksum verified."

tar -xzf "$tmpdir/$asset" -C "$tmpdir" || die "could not extract $asset"
[ -f "$tmpdir/serverctl" ] || die "archive does not contain serverctl"

mkdir -p "$INSTALL_DIR" || die "could not create $INSTALL_DIR"
[ -d "$INSTALL_DIR" ] || die "$INSTALL_DIR is not a directory"
[ -w "$INSTALL_DIR" ] || die "$INSTALL_DIR is not writable; pass --dir or fix its permissions (the installer never uses sudo)"

target="$INSTALL_DIR/serverctl"
staged="$INSTALL_DIR/.serverctl.tmp.$$"
cp "$tmpdir/serverctl" "$staged" || die "could not write to $INSTALL_DIR"
chmod 0755 "$staged"
if ! mv -f "$staged" "$target"; then
	rm -f "$staged"
	die "could not install to $target"
fi

case ":${PATH:-}:" in
*":$INSTALL_DIR:"*) ;;
*) warn "$INSTALL_DIR is not on PATH; add it to your shell profile" ;;
esac

if installed_version=$("$target" --version 2>/dev/null); then
	info "Installed $installed_version at $target"
else
	warn "installed at $target, but running it failed; check your glibc version"
fi
