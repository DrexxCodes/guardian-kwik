# Snapshots

A snapshot is the exact state of a project at one moment.

- **Manifest**: `{version:1, files:[{path,hash,size,mode}]}` sorted by path. Its SHA-256 over canonical JSON is the manifest hash, computed by both client and server. `mode` keeps the Unix permissions, including the executable bit. Windows has no executable bit, so files pushed from Windows are not marked executable: `chmod +x` a script after pulling it on Linux or macOS.
- **Archive**: deterministic zip (sorted, fixed timestamps), so unchanged content yields the same archive hash.
- **Version**: human label (`1.0.0`, `1.0.7-beta`, `2026.12.01-1530`, `dev-abc123`), unique per project, immutable. `latest` is reserved. It has a **channel** (alpha, beta, rc or prime) and an optional **message**, both fixed when it is pushed. A taken name gets `-a`, `-b`, ... and `--force` replaces it while keeping the old one as a bumped version: see [versions](versions.md).
- **Identity**: snapshot id, manifest hash and archive hash. Versions are references.

`gdrn push` without `--version` uses a timestamp version, and does nothing if an existing snapshot already has the same manifest hash. Only the creator of a project publishes versions; a contributor's push is a pending contribution: see [contributions](contributions.md).

Ignore rules (`.guardianignore`): comments, `!` negation, trailing `/` for directories, leading or inner `/` to anchor, `*`, `?`, `**`. `.guardian/` is always excluded. Symlinks are skipped, never followed.

Secret guard: see SECURITY.md.
