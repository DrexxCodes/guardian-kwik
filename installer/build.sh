#!/usr/bin/env bash
# Builds the installer payload (Windows binaries and wizard text).
# Works on Linux, macOS and Windows (Git Bash). Needs Go 1.24+.
# Afterwards, compile GuardianKwik.iss with Inno Setup on Windows (see README.md).
set -euo pipefail

VERSION="${VERSION:-0.3.0}"          # installer (suite) version
GUARDIAN_VERSION="${GUARDIAN_VERSION:-0.1.0}"
KWIK_VERSION="${KWIK_VERSION:-0.2.0}"
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
PAYLOAD="$HERE/payload"

rm -rf "$PAYLOAD"
mkdir -p "$PAYLOAD/info"

for arch in amd64 arm64; do
  mkdir -p "$PAYLOAD/$arch"
  echo "==> building windows/$arch"
  (cd "$ROOT/guardian" && GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/drexx-technologies/guardian/internal/version.Version=$GUARDIAN_VERSION" \
    -o "$PAYLOAD/$arch/gdrn.exe" ./cmd/gdrn)
  (cd "$ROOT/guardian" && GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/drexx-technologies/guardian/internal/version.Version=$GUARDIAN_VERSION" \
    -o "$PAYLOAD/$arch/guardian-server.exe" ./cmd/guardian-server)
  (cd "$ROOT/kwik" && GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=$KWIK_VERSION" -o "$PAYLOAD/$arch/kwik.exe" ./cmd/kwik)
done

echo "==> generating wizard text from INSTALL.md"
(cd "$HERE/tools/mdtotxt" && go run . "$ROOT/guardian/INSTALL.md" "$PAYLOAD/info/guardian.txt")
(cd "$HERE/tools/mdtotxt" && go run . "$ROOT/kwik/INSTALL.md" "$PAYLOAD/info/kwik.txt")

echo
echo "Payload ready in $PAYLOAD"
echo "Next, on Windows: ISCC.exe /DMyAppVersion=$VERSION GuardianKwik.iss"
