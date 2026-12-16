#!/bin/sh
# Tests install.sh against a locally built dist/ (run `make release-local VERSION=v0.0.0-ci` first).
# Usage: tests/install/test.sh   (from the repo root)
set -eu

ROOT=$(pwd)
TAG=v0.0.0-ci
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok   $*"; }

# T-48.2: arch mapping
MUNSHIJI_INSTALL_SOURCED=1
export MUNSHIJI_INSTALL_SOURCED
. "$ROOT/install.sh"
for c in "Darwin arm64 darwin_arm64" "Darwin x86_64 darwin_amd64" "Linux x86_64 linux_amd64" "Linux aarch64 linux_arm64"; do
	# shellcheck disable=SC2086
	set -- $c
	[ "$(target "$1" "$2")" = "$3" ] || fail "target $1 $2"
done
for c in "FreeBSD amd64" "Linux i686"; do
	# shellcheck disable=SC2086
	set -- $c
	out=$(target "$1" "$2" 2>&1) && fail "target $1 $2 should fail"
	case "$out" in *linux_arm64*) ;; *) fail "no supported list for $1 $2" ;; esac
done
ok "T-48.2 arch mapping"
unset MUNSHIJI_INSTALL_SOURCED
tgt=$(target "$(uname -s)" "$(uname -m)")

# Serve dist/ as <base>/download/<tag>/
work=$(mktemp -d)
srv=
cleanup() { [ -z "$srv" ] || kill "$srv" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT
mkdir -p "$work/srv/releases/download" "$work/tmp" "$work/home"
cp -R dist "$work/srv/releases/download/$TAG"

# A second "release" built for this machine only, for the upgrade check.
v2=v0.0.0-ci2
d2=$work/srv/releases/download/$v2
mkdir -p "$d2" "$work/stage/munshiji_${v2}_$tgt"
go build -ldflags "-X github.com/schadokar/munshiji/internal/version.Version=$v2" -o "$work/stage/munshiji_${v2}_$tgt/munshiji" ./cmd/munshiji
tar -C "$work/stage" -czf "$d2/munshiji_${v2}_$tgt.tar.gz" "munshiji_${v2}_$tgt"
(cd "$d2" && shasum -a 256 ./*.tar.gz | sed 's| \./| |' > checksums.txt)

# A tampered copy of the first release: one byte appended, checksums unchanged.
bad=$work/srv/releases/download/v0.0.0-bad
cp -R "$work/srv/releases/download/$TAG" "$bad"
for f in "$bad"/munshiji_*_"$tgt".tar.gz; do mv "$f" "$(echo "$f" | sed "s/$TAG/v0.0.0-bad/")"; done
printf x >> "$bad/munshiji_v0.0.0-bad_$tgt.tar.gz"
sed "s/$TAG/v0.0.0-bad/" "$bad/checksums.txt" > "$bad/c" && mv "$bad/c" "$bad/checksums.txt"

port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$work/srv" >/dev/null 2>&1 &
srv=$!
sleep 1
export MUNSHIJI_BASE_URL="http://127.0.0.1:$port/releases" HOME="$work/home" TMPDIR="$work/tmp"
bin=$HOME/.local/bin/munshiji
mkdir -p "$HOME/data" && echo keep > "$HOME/data/marker"

# T-48.3 install; T-48.6 PATH hint, no profile edits
out=$(MUNSHIJI_VERSION=$TAG PATH=/usr/bin:/bin:$PATH sh "$ROOT/install.sh" 2>&1) || fail "install: $out"
[ "$("$bin" version | cut -d' ' -f1)" = "$TAG" ] || fail "installed version: $("$bin" version)"
ok "T-48.3 install"
# shellcheck disable=SC2016
case "$out" in *'export PATH="$HOME/.local/bin:$PATH"'*) ;; *) fail "no PATH hint: $out" ;; esac
for f in "$HOME"/* "$HOME"/.[!.]*; do
	case "$f" in "$HOME/.local" | "$HOME/data") ;; *) fail "extra file in HOME: $f" ;; esac
done
ok "T-48.6 PATH hint, no profile edits"

# T-48.4 tampered archive
before=$(shasum -a 256 "$bin")
out=$(MUNSHIJI_VERSION=v0.0.0-bad sh "$ROOT/install.sh" 2>&1) && fail "tampered install succeeded"
case "$out" in *"checksum mismatch"*) ;; *) fail "no mismatch message: $out" ;; esac
[ "$(shasum -a 256 "$bin")" = "$before" ] || fail "binary changed"
[ -z "$(ls -A "$TMPDIR")" ] || fail "temp files left: $(ls -A "$TMPDIR")"
[ "$(ls -A "$HOME/.local/bin")" = munshiji ] || fail "stray files in bin dir"
ok "T-48.4 tampered archive"

# T-48.5 upgrade keeps data
MUNSHIJI_VERSION=$v2 sh "$ROOT/install.sh" >/dev/null 2>&1 || fail "upgrade failed"
[ "$("$bin" version | cut -d' ' -f1)" = "$v2" ] || fail "not upgraded"
[ "$(cat "$HOME/data/marker")" = keep ] || fail "data marker lost"
ok "T-48.5 upgrade"

# T-48.7 no version, redirect fails
out=$(MUNSHIJI_BASE_URL=http://127.0.0.1:1 sh "$ROOT/install.sh" 2>&1) && fail "should fail"
case "$out" in *MUNSHIJI_VERSION*) ;; *) fail "no MUNSHIJI_VERSION hint: $out" ;; esac
ok "T-48.7 redirect failure"
