#!/usr/bin/env bash
# End-to-end smoke test of the real binaries: server + two developers.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"; trap 'kill $SRV 2>/dev/null || true; rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bin"
(cd "$ROOT" && go build -o "$TMP/bin/gdrn" ./cmd/gdrn && go build -o "$TMP/bin/guardian-server" ./cmd/guardian-server)
export PATH="$TMP/bin:$PATH"
PORT="${PORT:-18787}"
GUARDIAN_ADMIN_PASSWORD=smoke-password guardian-server --data "$TMP/data" admin create alice >/dev/null
guardian-server --addr "127.0.0.1:$PORT" --data "$TMP/data" >"$TMP/server.log" 2>&1 & SRV=$!
for i in $(seq 1 50); do curl -sf "http://127.0.0.1:$PORT/v1/health" >/dev/null && break; sleep 0.1; done

export GUARDIAN_USER=alice GUARDIAN_PASSWORD=smoke-password
mkdir -p "$TMP/a/src" "$TMP/b"
echo '{"name":"demo"}' > "$TMP/a/package.json"; echo 'console.log(1)' > "$TMP/a/src/main.ts"; echo SECRET=1 > "$TMP/a/.env"
( export GUARDIAN_HOME="$TMP/homeA"; cd "$TMP/a"
  gdrn init demo; gdrn connect "127.0.0.1:$PORT"; gdrn login
  gdrn snapshot; gdrn push --version 1.0.0; gdrn push; gdrn status; gdrn snapshots list; gdrn projects list --json )
( export GUARDIAN_HOME="$TMP/homeB"; cd "$TMP/b"
  gdrn connect "127.0.0.1:$PORT"; gdrn login; gdrn pull demo@1.0.0
  test -f demo/src/main.ts && test ! -e demo/.env && echo "PULL OK" )
echo "SMOKE PASSED"
