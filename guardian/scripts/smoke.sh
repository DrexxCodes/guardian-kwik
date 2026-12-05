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
GUARDIAN_USER_PASSWORD=bob-password guardian-server --data "$TMP/data" user create bob >/dev/null
guardian-server --addr "127.0.0.1:$PORT" --data "$TMP/data" >"$TMP/server.log" 2>&1 & SRV=$!
for i in $(seq 1 50); do curl -sf "http://127.0.0.1:$PORT/v1/health" >/dev/null && break; sleep 0.1; done

export GUARDIAN_USER=alice GUARDIAN_PASSWORD=smoke-password
mkdir -p "$TMP/a/src" "$TMP/b"
echo '{"name":"demo"}' > "$TMP/a/package.json"; echo 'console.log(1)' > "$TMP/a/src/main.ts"; echo SECRET=1 > "$TMP/a/.env"
( export GUARDIAN_HOME="$TMP/homeA"; cd "$TMP/a"
  gdrn init demo; gdrn connect "127.0.0.1:$PORT"; gdrn login
  gdrn snapshot; gdrn push --version 1.0.0; gdrn push; gdrn status; gdrn snapshots list; gdrn projects list --json
  echo 'console.log(2)' > src/main.ts; echo 'new' > src/extra.ts
  gdrn diff; gdrn diff --zip "$TMP/changes.zip"
  grep -aq 'src/main.ts' "$TMP/changes.zip" && grep -aq 'src/extra.ts' "$TMP/changes.zip" && echo "DIFF OK"
  # channels, duplicate names, --force and bumped versions
  gdrn push --version 1.1.0 --beta | grep '1.1.0-beta' >/dev/null
  echo 'console.log(3)' > src/main.ts; gdrn push --version 1.0.0 2>&1 | grep 'will make this version 1.0.0-a' >/dev/null
  echo 'console.log(4)' > src/main.ts; gdrn push --version 1.0.0 --force | grep 'kept as bumped #1' >/dev/null
  gdrn bumped | grep '1.0.0' >/dev/null
  gdrn bumped restore 1 | grep 'demo@1.0.0-b' >/dev/null && echo "VERSIONS OK"
  # clean removes the local archives, never the project, and push still works
  test -n "$(ls -A .guardian/snapshots)"
  gdrn clean --dry-run | grep 'Nothing was removed' >/dev/null
  test -n "$(ls -A .guardian/snapshots)"
  gdrn clean --yes | grep 'Removed' >/dev/null
  test -z "$(ls -A .guardian/snapshots)" && test -f .guardian/project.yaml && test -f src/main.ts
  echo 'console.log(5)' > src/main.ts; gdrn push --version 1.2.0 --quiet && echo "CLEAN OK" )
( export GUARDIAN_HOME="$TMP/homeB" GUARDIAN_USER=bob GUARDIAN_PASSWORD=bob-password; cd "$TMP/b"
  gdrn connect "127.0.0.1:$PORT"; gdrn login; gdrn pull demo@1.0.0
  test -f demo/src/main.ts && test ! -e demo/.env && echo "PULL OK"
  # bob is a contributor: his push waits for alice
  cd demo; echo 'console.log("bob")' > src/main.ts
  gdrn push -m "bob's change" | grep 'Submitted for review as contribution #1' >/dev/null
  if gdrn push --beta 2>/dev/null; then echo "contributor --beta must fail"; exit 1; fi
  gdrn status | grep 'contributor (ctbr)' >/dev/null && echo "CONTRIBUTOR OK" )
( export GUARDIAN_HOME="$TMP/homeA"; cd "$TMP/a"
  gdrn pending | grep 'bob' >/dev/null
  gdrn pending pull 1 --force >/dev/null
  grep -q bob src/main.ts
  gdrn push --version 2.0.0 --approve 1 | grep 'Approved contribution #1 from bob' >/dev/null
  gdrn pending | grep 'No pending' >/dev/null && echo "APPROVE OK" )
echo "SMOKE PASSED"
