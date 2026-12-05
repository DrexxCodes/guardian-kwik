#!/usr/bin/env bash
# Builds gdrn, guardian-server and kwik for one OS/architecture and packs them.
#
#   package.sh <version> <goos> <goarch> [outdir]
#   package.sh 1.0.7 linux amd64 dist
#
# Output: <outdir>/guardian-kwik_<version>_<goos>_<goarch>.tar.gz (.zip for windows).
# Pure Go with CGO off, so every target cross-compiles from any host. Used by
# .github/workflows/release.yml, and runnable by hand to try a release locally.
set -euo pipefail

if [ "$#" -lt 3 ]; then
  echo "usage: $0 <version> <goos> <goarch> [outdir]" >&2
  exit 2
fi
version="$1" goos="$2" goarch="$3" out="${4:-dist}"
case "$goos" in linux | darwin | windows) ;; *) echo "unsupported goos: $goos" >&2; exit 2 ;; esac
case "$goarch" in amd64 | arm64) ;; *) echo "unsupported goarch: $goarch" >&2; exit 2 ;; esac

root="$(cd "$(dirname "$0")/../.." && pwd)"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
ext=""
[ "$goos" = windows ] && ext=".exe"
name="guardian-kwik_${version}_${goos}_${goarch}"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/$name"

export CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch"
gver="-s -w -X github.com/drexx-technologies/guardian/internal/version.Version=${version}"
echo "==> $goos/$goarch ($version)"
(cd "$root/guardian" && go build -trimpath -ldflags "$gver" -o "$stage/$name/gdrn$ext" ./cmd/gdrn)
(cd "$root/guardian" && go build -trimpath -ldflags "$gver" -o "$stage/$name/guardian-server$ext" ./cmd/guardian-server)
(cd "$root/kwik" && go build -trimpath -ldflags "-s -w -X main.version=${version}" -o "$stage/$name/kwik$ext" ./cmd/kwik)
cp "$root/README.md" "$root/CHANGELOG.md" "$stage/$name/"
[ -f "$root/LICENSE" ] && cp "$root/LICENSE" "$stage/$name/"

if [ "$goos" = windows ]; then
  (cd "$stage" && zip -qr "$out/$name.zip" "$name")
  echo "$out/$name.zip"
else
  tar -C "$stage" -czf "$out/$name.tar.gz" "$name"
  echo "$out/$name.tar.gz"
fi
