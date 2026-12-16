#!/bin/sh
# Prints the Homebrew formula for a release.
# Usage: render.sh <tag> <checksums.txt> <base-url>   e.g. render.sh v1.2.3 dist/checksums.txt https://github.com/schadokar/munshiji/releases
set -eu

[ $# -eq 3 ] || { echo "usage: render.sh <tag> <checksums.txt> <base-url>" >&2; exit 2; }
tag=$1 sums=$2 base=$3
dir=$(dirname "$0")

sha() { # sha <os_arch>: the checksum of that archive, or exit
	s=$(grep " munshiji_${tag}_$1.tar.gz\$" "$sums" | cut -d' ' -f1)
	[ -n "$s" ] || { echo "render.sh: no checksum for munshiji_${tag}_$1.tar.gz in $sums" >&2; exit 1; }
	echo "$s"
}

da=$(sha darwin_arm64)
dx=$(sha darwin_amd64)
la=$(sha linux_arm64)
lx=$(sha linux_amd64)

sed -e "s|@VERSION@|${tag#v}|" -e "s|@TAG@|$tag|g" -e "s|@BASE@|$base|g" \
	-e "s|@SHA_DARWIN_ARM64@|$da|" -e "s|@SHA_DARWIN_AMD64@|$dx|" \
	-e "s|@SHA_LINUX_ARM64@|$la|" -e "s|@SHA_LINUX_AMD64@|$lx|" \
	"$dir/munshiji.rb.tmpl"
