# Testing

```bash
cd guardian && make test     # go test -race ./...
make smoke                   # real binaries, real server, two developers
```
| Category | Where |
|---|---|
| unit | hashing, ignore, zipex, storage, snapshots (manifest, scanner, builder), auth and authorization matrix, config, yamlmini, jsonstore |
| integration | `tests/e2e` (app, HTTP client, API, services, store, filesystem) |
| protocol and security | `tests/e2e/security_test.go` (auth, roles, tampering, manifest validation, malicious archives) |
| end to end | `tests/e2e/flow_test.go` (A pushes, B pulls, dedup, restore safety, status), `tests/e2e/diff_test.go` (diff lists, zip contents, overwrite guard, secret guard, CLI output, help and colors), `cmd/gdrn/color_test.go` (when color is allowed), `tests/e2e/review_test.go` (roles, contributions and approval, channels, taken names and suffixes, `--force`, bumped restore, concurrent pushes, the CLI end to end), `internal/snapshots/labels_test.go` (suffixes and labels), `tests/e2e/clean_test.go` (what `clean` removes and never removes, symlinks, recent temp files, the command) |
| binaries | `scripts/smoke.sh` |

Malicious archive fixtures are generated in code (`internal/zipex/zipex_test.go` and `tests/e2e/security_test.go`) so no dangerous files are committed. Fixture projects are built per test with temp directories.
