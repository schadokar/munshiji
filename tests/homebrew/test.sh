#!/bin/sh
# render.sh against a sample checksums.txt: golden file, repeatable, and a missing archive fails.
# Usage: tests/homebrew/test.sh   (from the repo root)
set -eu

here=tests/homebrew
render=packaging/homebrew/render.sh
fail() { echo "FAIL: $*" >&2; exit 1; }
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

# T-49.1 golden file
sh $render v1.2.3 $here/checksums.txt https://example.test/releases > "$out/a.rb"
cmp "$out/a.rb" $here/golden.rb || fail "output differs from $here/golden.rb"
echo "ok   T-49.1 golden file"

# T-49.1 a missing archive is named
grep -v linux_arm64 $here/checksums.txt > "$out/short.txt"
if msg=$(sh $render v1.2.3 "$out/short.txt" https://example.test/releases 2>&1); then fail "missing checksum accepted"; fi
case "$msg" in *linux_arm64*) ;; *) fail "message does not name linux_arm64: $msg" ;; esac
echo "ok   T-49.1 missing checksum"

# T-49.2 same input, same bytes
sh $render v1.2.3 $here/checksums.txt https://example.test/releases > "$out/b.rb"
cmp "$out/a.rb" "$out/b.rb" || fail "output not repeatable"
echo "ok   T-49.2 repeatable"
