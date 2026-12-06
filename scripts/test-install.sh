#!/bin/sh
# Exercises install.sh against a local fake release. No network, no Go build:
# the "binary" is a shell stub, so this validates the installer mechanics
# (version pinning, checksums, extraction, install dir, libc/arch preflight).
#
# Run: sh scripts/test-install.sh

set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
installer="$root/install.sh"
[ -f "$installer" ] || {
	printf 'FAIL: %s not found\n' "$installer" >&2
	exit 1
}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/serverctl-install-test.XXXXXX")
server_pid=
cleanup() {
	if [ -n "${server_pid:-}" ]; then
		kill "$server_pid" 2>/dev/null || true
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT HUP INT TERM

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

pass() {
	printf 'ok: %s\n' "$*"
}

command -v python3 >/dev/null 2>&1 || fail "python3 is required for the test server"
command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is required"

version=v9.9.9
version_number=${version#v}
case $(uname -m) in
aarch64 | arm64) arch=arm64 ;;
*) arch=amd64 ;;
esac
asset="serverctl_${version_number}_linux_${arch}.tar.gz"

mkdir -p "$tmp/bin" "$tmp/release/download/$version" "$tmp/bad-release/download/$version"

cat >"$tmp/bin/serverctl" <<'EOF'
#!/bin/sh
printf 'serverctl test-build\n'
EOF
chmod 0755 "$tmp/bin/serverctl"
tar -czf "$tmp/release/download/$version/$asset" -C "$tmp/bin" serverctl
(
	cd "$tmp/release/download/$version"
	sha256sum "$asset" >checksums.txt
)

cp "$tmp/release/download/$version/$asset" "$tmp/bad-release/download/$version/$asset"
printf '0000000000000000000000000000000000000000000000000000000000000000  %s\n' "$asset" \
	>"$tmp/bad-release/download/$version/checksums.txt"

port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$tmp" >/dev/null 2>&1 &
server_pid=$!

ready=no
tries=0
while [ "$tries" -lt 50 ]; do
	if curl -fsS "http://127.0.0.1:$port/release/download/$version/checksums.txt" >/dev/null 2>&1; then
		ready=yes
		break
	fi
	tries=$((tries + 1))
	sleep 0.1
done
[ "$ready" = yes ] || fail "the fake release server did not start"

sh "$installer" --help >/dev/null || fail "--help failed"
pass "--help exits zero"

out="$tmp/install"
SERVERCTL_RELEASES_BASE="http://127.0.0.1:$port/release/download" \
	sh "$installer" --version "$version" --dir "$out" >/dev/null
[ -x "$out/serverctl" ] || fail "serverctl was not installed as an executable"
got=$("$out/serverctl" --version)
[ "$got" = "serverctl test-build" ] || fail "unexpected installed binary output: $got"
pass "installs a checksum-verified release"

if SERVERCTL_RELEASES_BASE="http://127.0.0.1:$port/bad-release/download" \
	sh "$installer" --version "$version" --dir "$tmp/bad-install" >/dev/null 2>"$tmp/bad.log"; then
	fail "installer accepted a bad checksum"
fi
[ ! -e "$tmp/bad-install/serverctl" ] || fail "installer wrote the binary after a checksum failure"
grep -q "checksum mismatch" "$tmp/bad.log" || fail "checksum failure message missing"
pass "rejects a bad checksum"

mkdir -p "$tmp/fakebin"
cat >"$tmp/fakebin/ldd" <<'EOF'
#!/bin/sh
printf 'musl libc (x86_64)\n'
EOF
chmod 0755 "$tmp/fakebin/ldd"
if PATH="$tmp/fakebin:$PATH" SERVERCTL_RELEASES_BASE="http://127.0.0.1:$port/release/download" \
	sh "$installer" --version "$version" --dir "$tmp/musl-install" >/dev/null 2>"$tmp/musl.log"; then
	fail "installer accepted musl libc"
fi
grep -q "musl libc detected" "$tmp/musl.log" || fail "musl failure message missing"
pass "rejects musl libc"

cat >"$tmp/fakebin/uname" <<'EOF'
#!/bin/sh
case "$1" in
-s) printf 'Linux\n' ;;
-m) printf 'mips\n' ;;
*) printf 'unknown\n' ;;
esac
EOF
chmod 0755 "$tmp/fakebin/uname"
if PATH="$tmp/fakebin:$PATH" SERVERCTL_RELEASES_BASE="http://127.0.0.1:$port/release/download" \
	sh "$installer" --version "$version" --dir "$tmp/arch-install" >/dev/null 2>"$tmp/arch.log"; then
	fail "installer accepted an unsupported architecture"
fi
grep -q "unsupported architecture" "$tmp/arch.log" || fail "architecture failure message missing"
pass "rejects an unsupported architecture"

if [ "$(id -u)" -ne 0 ]; then
	mkdir -p "$tmp/read-only"
	chmod 0555 "$tmp/read-only"
	if SERVERCTL_RELEASES_BASE="http://127.0.0.1:$port/release/download" \
		sh "$installer" --version "$version" --dir "$tmp/read-only" >/dev/null 2>"$tmp/ro.log"; then
		chmod 0755 "$tmp/read-only"
		fail "installer wrote into a read-only directory"
	fi
	chmod 0755 "$tmp/read-only"
	grep -q "is not writable" "$tmp/ro.log" || fail "read-only failure message missing"
	pass "refuses a read-only target directory"
fi

printf 'all installer tests passed\n'
