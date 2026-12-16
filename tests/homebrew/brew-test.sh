#!/bin/sh
# Installs the rendered formula from a local tap and a local dist/ (run `make release-local VERSION=v0.0.0-ci` first).
# Leaves brew as it found it. Usage: tests/homebrew/brew-test.sh   (from the repo root)
set -eu

TAG=v0.0.0-ci
TAP=local/munshiji-ci
fail() { echo "FAIL: $*" >&2; exit 1; }

# Refuse to run where it could clash with a real install.
! curl -s -o /dev/null http://127.0.0.1:7070/ || fail "port 7070 is in use"
! brew tap | grep -q "^$TAP\$" || fail "tap $TAP already exists"
! brew list --formula | grep -qx munshiji || fail "munshiji is already installed with brew"
! brew search --formula "/^munshiji\$/" 2>/dev/null | grep -qx munshiji || fail "a munshiji formula already exists in another tap"

work=$(mktemp -d)
cleanup() {
	brew services stop munshiji >/dev/null 2>&1 || true
	brew uninstall munshiji >/dev/null 2>&1 || true
	brew untap "$TAP" >/dev/null 2>&1 || true
	rm -rf "$work" "$(brew --prefix)/var/log/munshiji.log"
}
trap cleanup EXIT

export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1 HOMEBREW_NO_INSTALL_CLEANUP=1

# <base>/download/<tag>/ as in the real release layout
mkdir -p "$work/releases/download"
cp -R dist "$work/releases/download/$TAG"

brew tap-new --no-git "$TAP" >/dev/null
sh packaging/homebrew/render.sh "$TAG" dist/checksums.txt "file://$work/releases" > "$(brew --repository "$TAP")/Formula/munshiji.rb"

brew install "$TAP/munshiji"
brew test "$TAP/munshiji"
echo "ok   T-49.3 install and test"
brew audit --strict "$TAP/munshiji"
echo "ok   T-49.3 audit"

# The service uses the default data folder, so never start it on a machine that already has one.
if [ "$(uname -s)" = Darwin ]; then data="$HOME/Library/Application Support/munshiji"; else data="${XDG_CONFIG_HOME:-$HOME/.config}/munshiji"; fi
if [ -e "$data" ]; then
	echo "skip T-49.4: data folder exists ($data); run it on a clean machine or in CI"
	exit 0
fi

brew services start "$TAP/munshiji"
i=0
until curl -sf http://127.0.0.1:7070/setup >/dev/null; do
	i=$((i + 1))
	if [ $i -gt 10 ]; then
		brew services info "$TAP/munshiji" || true
		cat "$(brew --prefix)/var/log/munshiji.log" || true
		fail "no answer on :7070/setup within 10 s"
	fi
	sleep 1
done
echo "ok   T-49.4 service answers"
brew services stop "$TAP/munshiji"
i=0
while curl -s -o /dev/null http://127.0.0.1:7070/; do
	i=$((i + 1))
	[ $i -le 10 ] || fail "port 7070 still in use after stop"
	sleep 1
done
echo "ok   T-49.4 service stopped"
