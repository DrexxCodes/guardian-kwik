# Changelog

All notable changes to this project are documented here.

## [Unreleased]

### Added
- `gdrn diff [version] [--zip FILE] [--force]`: lists added (`A`), modified (`M`) and removed (`D`) files since the latest snapshot, or since `version`. Files are compared by SHA-256 using the same ignore rules and secret guard as `push`. `--zip` writes the added and modified files to a zip at their project paths. It refuses to overwrite an existing file without `--force`, writes atomically, re-hashes files while archiving, never zips a previous zip into itself, and warns when the zip is inside the project. Removed files are listed but cannot be zipped. `--json` is supported. There is no `--include-secrets` on `diff`.
- Color coded `diff` output in terminals: green `A`, yellow `M`, red `D`, matching summary counts, green `Zipped...` and `No local changes` lines, yellow warnings. Off for pipes and files, `--json`, `--no-color` and `NO_COLOR`/`TERM=dumb`. Letters are always printed, so color is never the only signal. Windows consoles get ANSI processing switched on at startup (plain text if that fails).
- `gdrn status` now points to `gdrn diff` when there are local changes.
- Docs: `docs/guardian/diff.md`; command tables and examples in the root README, client guide, CI guide and installer wizard text (`guardian/INSTALL.md`).
- New global flag `--no-color` (every command).
- Tests: `tests/e2e/diff_test.go` (lists, zip contents, overwrite and folder guards, zip inside the project, compare with an older version, only-removals, before first push, CLI text, `--json`, `--help`, colors), `cmd/gdrn/color_test.go`, and a `diff` step in `scripts/smoke.sh`.

- **Two roles per project: creator (`ctor`) and contributor (`ctbr`).** The creator is whoever made the project (first push); everyone else on the server is automatically a contributor, no invitations. Server admins (`admin create`) act as creator on every project. New `guardian-server user create <name>` makes regular accounts, with an installer Start menu shortcut and `scripts/create-user.ps1`. See `docs/guardian/authorization.md`.
- **Contributions.** A contributor's `gdrn push -m "message"` no longer creates a version: it becomes a numbered pending contribution. New `gdrn pending` (list, `show`, `pull`, `dismiss`) lets the creator read the messages, pull a contribution to review it, and accept it by pushing it back with `gdrn push --approve N`. Contributors see only their own and can withdraw them. `gdrn status` shows your role and, for creators, how many contributions are waiting. See `docs/guardian/contributions.md`.
- **Channels.** `gdrn push --alpha | --beta | --rc | --RC | --prime` (creator only): `--version 1.0.7 --beta` makes `1.0.7-beta`, `--prime` (the default) is the plain stable `1.0.7`. Snapshots record their channel and an optional `-m` message; `snapshots list` shows them.
- **Taken version names.** Pushing a version that exists no longer fails: it prints "A version like this already exists on the gdrn server, gdrn will make this version 1.0.7-a" and creates `-a` (then `-b`, ... `-z`, `-aa`, ...). Identical content is "Nothing changed" instead of a copy.
- **`--force` and bumped versions.** `gdrn push --force` takes the name; the replaced version is kept as bumped. `gdrn bumped` lists them and `gdrn bumped restore N [--version V]` brings one back under `V`, or its old name, or the first free `-a`, `-b`, ... It is the same snapshot with the same hashes. See `docs/guardian/versions.md`.
- **Release automation.** `.github/workflows/release.yml` builds on a version tag (`v1.0.7`): `gdrn`, `guardian-server` and `kwik` for Linux, macOS and Windows on amd64 and arm64, the Windows installer, `SHA256SUMS`, a GitHub Release with notes from this file (tags with a suffix are pre-releases), and a multi-arch Docker image on GHCR. A manual "Run workflow" does a dry run. See `docs/deployment/releases.md`.
- `gdrn clean [--keep N] [--dry-run] [--yes]` frees disk space by removing the snapshot archives that `push` and `snapshot` leave in `.guardian/snapshots` (each push builds a full zip) and leftovers of crashed operations in `.guardian/tmp`. Everything it removes is rebuilt when needed. It never touches project files, `project.yaml`, server data or symbolic links, leaves temp items younger than an hour alone, asks before removing unless `--yes`, and `--json` needs `--yes` or `--dry-run`. See `docs/guardian/clean.md`.
- API: `POST /v1/projects/{id}/submissions`, `GET /v1/projects/{id}/submissions`, `GET /v1/submissions/{id}`, `POST /v1/submissions/{id}/dismiss`, `GET /v1/projects/{id}/bumped`, `POST /v1/projects/{id}/bumped/{ref}/restore`; snapshot create takes `channel`, `message`, `force`, `approves`; project responses carry `role`.

### Changed
- Two tests no longer expect the Unix executable bit to survive on Windows, which has none (found by the first Windows test run in CI). Files pushed from a Windows machine carry no executable bit, so run `chmod +x` on a script after pulling it on Linux or macOS.
- **Every signed-in user can now see and pull every project.** Before, a project was visible only to its owner and anyone granted a role (which no command could do). If you need groups that cannot see each other's code, run separate servers. See SECURITY.md.
- The old owner/admin/developer/viewer roles and the permissions store are gone. Existing projects keep their creator; `permissions.json` is no longer read.
- Pushing a version name that is already taken creates `-a`, `-b`, ... instead of failing with a conflict (the API behaves the same).
- `Dockerfile.guardian` cross-compiles for multi-arch builds and stamps the version.
- `installer/build.ps1` now finds Inno Setup 7 as well as 6, and the `Program Files (x86)` lookup that never worked is fixed (it needed `${env:ProgramFiles(x86)}`). `GuardianKwik.iss` uses a numeric file version, so pre-release installers compile.
- `LocalChanges` and `diff` share one comparison, so `status` and `diff` always agree on the count.

## [0.3.0] - 2026-12-03

Kwik v0.2.0, plus a Windows installer for Guardian and Kwik. Guardian is unchanged (v0.1.0).

### Added
- `kwik run <script> [-- args]`: runs package.json scripts (with `pre` and `post` scripts), `node_modules/.bin` and the project Node first on PATH, npm-style environment variables, exit code pass-through, graceful Ctrl+C.
- `kwik exec <command>`: runs a binary from `node_modules/.bin`, the project Node or PATH.
- `kwik remove <package>...`: removes dependencies, prunes `node_modules` and `kwik.lock`. Failed removals change nothing.
- `kwik runtime install|list|use|remove` and `kwik init --node`: Node.js runtime management with SHA-256 verification and hardened extraction (tar.gz and zip, safe relative symlinks only). `runtime.node` in `kwik.yaml` selects the version. `KWIK_NODE_DIST` overrides the download server.
- Windows support work: `.cmd` launchers in `node_modules\.bin` instead of symlinks, `cmd.exe` script runner, tests and vet clean for `GOOS=windows`.
- Windows installer (`installer/`): Inno Setup script with component choice (Guardian, Guardian Server, Kwik), per-product information pages, optional PATH, firewall and Node runtime tasks, x64 and ARM64 payloads, clean uninstall that keeps user data, silent install switches. Build scripts (`build.ps1`, `build.sh`) and a small Go tool that turns `INSTALL.md` into wizard text.
- `guardian/INSTALL.md` and `kwik/INSTALL.md`: plain-language descriptions used by the installer.
- Docs: detailed installation guide in the root README, `installer/README.md` (end-user guide, silent install, maintainer build steps, signing, test checklist), `docs/kwik/runtime.md`.
- Tests: runtime manager against a fake Node distribution (resolution, checksum mismatch, hostile archives), `run`, `exec`, `remove` and project-runtime end-to-end tests, installer text converter.

### Changed
- Kwik binary version is 0.2.0. Root README status, roadmap and install sections rewritten.
- End-to-end tests no longer depend on Unix-only syscalls.

### Known limitations
- The Inno Setup script has not been compiled or run yet (no Inno Setup in the build environment). Follow the test checklist in `installer/README.md`.
- Windows behavior (hard links, `.cmd` shims, `cmd.exe` runner) is cross-compiled and vetted but not run on a real Windows machine.
- Package lifecycle scripts, workspaces, registry authentication and `pnpm`/`yarn` lock import are still not supported.

## [0.2.0] - 2026-12-03

Adds **Kwik v0.1.0**, the local dependency manager. Guardian is unchanged.

### Added
- New standalone Go module `kwik/` (stdlib only, no dependency on Guardian) with the `kwik` CLI: `init`, `install` (`--ci`, `--offline`), `add` (`--dev`, `--offline`), `link` (`--dev`, `--yes`), `list` (`--store`), `clean` (`--dry-run`). Global flags `--json`, `--quiet`, `--verbose`, `--registry`.
- Shared immutable package store (`~/.kwik/store`) with read-only files, atomic moves into place, `store_id` tree hashes and a `PackageStore` interface.
- npm registry client with dist-tag, exact and range resolution, an offline store-backed registry, and a chain and offline registry for `--ci`.
- npm semver implementation (ranges, hyphen ranges, x-ranges, prerelease rules).
- Resolver that builds an npm-style hoisted tree with nesting on version conflicts, cycle safety, optional dependency and `os`/`cpu` filtering, and prior-lock reuse.
- `kwik.lock` (deterministic, path-keyed) and optional `kwik.yaml`. `package-lock.json` v2 and v3 are accepted as an install source.
- Conventional `node_modules`: real directories hard-linked from the store (copy fallback), `.bin` links, incremental reinstall and pruning via `node_modules/.kwik-state.json`.
- Order-preserving `package.json` editing that keeps your key order and indentation.
- Verified downloads (SRI sha512, sha256, sha1) and hardened tarball extraction.
- Environment records and `kwik clean` garbage collection.
- Tests: unit, in-memory fake npm registry end to end tests (conflicts, lock reuse, offline, `--ci`, tamper, hostile archives, link prompt, clean, CLI) and a real Node resolution test.
- Docs: Kwik README, getting started, package store, lockfile, security, limitations, architecture, ADR 0007 (hard-linked node_modules) and ADR 0008 (lock as prior). `kwik/Makefile`.

### Changed
- Root README and docs index now cover Kwik. ADR 0004 is marked implemented.

### Known limitations
- npm registry and public packages only. No lifecycle scripts, peer dependencies, workspaces, git, file or alias dependencies, `pnpm-lock.yaml` or `yarn.lock` import. See `docs/kwik/limitations.md`.
- No daemon, `kwik run`, runtime management, Kwik View or Guardian integration yet.

## [0.1.0] - 2026-12-02

First release: Guardian core (PRD phases 1 to 4, plus login and machine registration).

### Added
- Go module with zero third party dependencies, split into `cmd/`, `internal/` and `pkg/`.
- Typed errors (`pkg/gerr`) that survive the HTTP boundary.
- SHA-256 content addressing with sharded filesystem layout and deduplication.
- `zipex`: deterministic streaming zip creation and hardened extraction (traversal, absolute paths, backslashes, symlinks, devices, FIFOs, duplicates, setuid bits, size and file limits).
- `.guardianignore` rules plus a secret guard that withholds `.env`, keys and credentials by default.
- Snapshot manifests with canonical hashing, validation, and idempotent local snapshots.
- Guardian server: `/v1` HTTP API, auth (PBKDF2 passwords, hashed session tokens), roles (owner, admin, developer, viewer), audit log, machine registration, graceful shutdown, structured JSON logs.
- Repository interfaces with an atomic JSON file store (PocketBase stays an adapter to add).
- Transport independent `protocol.Client` interface and HTTP implementation.
- `gdrn` CLI: init, connect, login, logout, status, snapshot, snapshots, push, pull, restore, projects, machines, server.
- Restore safety: staging directory, manifest verification, conflict prompt, `--force`.
- Tests: unit, integration, end to end (two developers), security (traversal, tampering, authorization), binary smoke test.
- Docs, ADRs, Dockerfile, docker-compose, Makefile.

### Known limitations
- PocketBase adapter, mDNS discovery, packages, tags, diff, GC and metrics are not implemented yet.
- Objects are shared across projects and gated by capability (push or read rights on any project).
- Pull downloads the whole archive (objects are deduplicated on upload and storage, archives are per snapshot).
- Windows: file mode bits are approximate; symlink protection is tested on Unix only.
