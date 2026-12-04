# PocketBase adapter plan

v0.1 ships `internal/repository/jsonstore`. To add PocketBase, implement the interfaces in `internal/repository` in a new package `internal/repository/pocketbase` and select it in `internal/server`. Nothing else changes.

Collections and fields (PRD section 24):

| Collection | Fields |
|---|---|
| users | id, username, password_hash, admin, created_at |
| projects | id, name, slug (unique), owner, created_at, updated_at |
| snapshots | id, project, version, manifest_hash, archive_hash, size, archive_size, file_count, created_by, machine, created_at; unique (project, version); no update rule |
| machines | id, user, name, hostname, platform, architecture, guardian_version, last_seen, created_at |
| permissions | project, user, role; unique (project, user) |
| sessions | id, user, token_hash, created_at, expires_at |
| audit_logs | id, user, machine, action, resource, timestamp; create only |
| packages | id, name, ecosystem, version, integrity, artifact_hash, size, created_at (future) |

Run the repository contract tests (`internal/repository/jsonstore` tests are the template) against the new adapter.
