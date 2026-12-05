# Guardian server

## What it owns
HTTP API, authentication, authorization, project and snapshot metadata, object and archive storage, machine registration, audit logging.

## Run it
```bash
guardian-server admin create jerry            # first admin; password from prompt or GUARDIAN_ADMIN_PASSWORD
guardian-server user create alice             # a teammate; password from prompt or GUARDIAN_USER_PASSWORD
guardian-server --addr :8787 --data ./guardian-data
```
Flags: `--addr` (env `GUARDIAN_ADDR`), `--data` (env `GUARDIAN_DATA`), `--max-upload-bytes`, `--log-level` (env `GUARDIAN_LOG_LEVEL`), `--version`.

Logs are JSON lines on stdout, for example `{"event":"snapshot_created",...}`. Secrets are never logged.

## Data layout
```text
guardian-data/
  metadata/   JSON collections (projects, snapshots, submissions, bumped, users, sessions, machines, audit_logs)
  objects/    sha256/ab/cdef...   file contents, content addressed
  archives/   sha256/ab/cdef...   snapshot zip archives
  packages/   reserved for package distribution
  temporary/  in-flight uploads (same filesystem so renames are atomic)
```
Back up the whole directory together (see [linux](../deployment/linux.md)).

## Health
`GET /v1/health` is public and returns status, version and API version.
