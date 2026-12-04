# Kwik

**Developed by Drexx Technologies**

Kwik is a local dependency manager for Node projects. It keeps one shared, immutable package store per machine and builds a completely conventional `node_modules` from it.

> A normal project must remain a normal project.

- `package.json` stays the source of truth. Kwik edits it in place and keeps your key order and indentation.
- `node_modules` is a real, npm-shaped directory tree. Node, bundlers, editors, Docker and Vercel need no Kwik knowledge.
- Packages are downloaded once per machine, verified, and shared between projects with hard links, so a second project that uses `react` costs almost no disk space or time.
- Installs are reproducible (`kwik.lock`) and work offline for anything already in the store.

Kwik is a standalone Go module with no third party dependencies. It does not import Guardian.

## Install

### Windows installer (easiest)

Run `GuardianKwik-Setup-<version>.exe` and choose **Kwik** (or both Guardian and Kwik). The wizard explains what Kwik does, installs `kwik.exe`, and can add it to your PATH and download a Node.js runtime. Full walkthrough, silent install flags, upgrade, uninstall and troubleshooting: [../installer/README.md](../installer/README.md). A plain-language description is in [INSTALL.md](INSTALL.md).

### From source (Windows, macOS, Linux)

Requires Go 1.24 or newer and nothing else.

```bash
cd kwik
make build            # writes bin/kwik   (bin\kwik.exe on Windows)
make install          # optional: go install into your Go bin folder
```

Without `make`:

```powershell
cd kwik
go build -o bin\kwik.exe .\cmd\kwik
```

Then put the `bin` folder (or Go's bin folder) on your PATH and check it works:

```bash
kwik --version
```

### First run checklist

1. `kwik runtime install lts` once per machine, if you do not already have Node.js (optional: Kwik installs packages without Node).
2. In your project: `kwik init` (add `--node 22` to pin a Node version).
3. `kwik add <package>` or `kwik install`.
4. `kwik run <script>`.

## Quick start

```bash
cd my-project
kwik init                    # creates kwik.yaml (and package.json if you have none)
kwik add react               # writes "react": "^18.3.1", installs it
kwik add -D typescript       # devDependencies
kwik install                 # make node_modules match package.json
kwik install --ci            # strict, lockfile only, for CI
kwik remove react            # remove a dependency, prune node_modules
kwik run build               # run a package.json script (pre and post scripts too)
kwik exec tsc --version      # run a binary from node_modules/.bin
kwik runtime install 22      # download and verify Node.js 22
kwik runtime use 22          # make this project use it (saved in kwik.yaml)
kwik install --offline       # only packages already in the store
kwik link lodash             # add from the local store, no network
kwik list                    # direct dependencies, locked and installed versions
kwik list --store            # everything in the shared store
kwik clean --dry-run         # preview store garbage collection
```

Every command accepts `--json`, `--quiet`, `--verbose` and `--registry <url>`.

## Commands

| Command | What it does |
|---|---|
| `kwik init [name]` | Creates `kwik.yaml`. Creates `package.json` only if missing. Never touches existing dependencies. |
| `kwik install` (`i`) | Resolves, fills the store, writes `kwik.lock`, builds `node_modules`. `--ci` forbids new resolution. `--offline` uses the store only. |
| `kwik add <pkg[@spec]>...` | Resolves, installs, then records the dependency. `-D/--dev` for dev dependencies. `package.json` is only rewritten after the install succeeds. |
| `kwik remove <pkg>...` (`rm`) | Removes dependencies from `package.json`, then prunes `node_modules` and `kwik.lock`. Unknown names are an error and change nothing. |
| `kwik run <script> [-- args]` | Runs a `package.json` script (with `pre<name>` and `post<name>`) with `node_modules/.bin` and the project's Node first on PATH. Exit codes pass through. |
| `kwik exec <cmd> [args]` | Runs a command found in `node_modules/.bin`, the project Node or PATH. |
| `kwik runtime install\|list\|use\|remove` | Manages Node.js runtimes under `~/.kwik/runtimes`. See [docs/kwik/runtime.md](../docs/kwik/runtime.md). |
| `kwik link <pkg[@exact]>...` | Like add, but only from the store. An exact version that is missing asks `[y/N]` before downloading. Non-interactive runs refuse unless `--yes`. |
| `kwik list` (`ls`) | Direct dependencies with locked and installed versions. `--store` lists the store. |
| `kwik clean` | Removes store packages that no known project uses. `--dry-run` previews. |

What `kwik add` writes: no version or a dist-tag becomes `^<resolved version>`; an exact version stays exact; a range stays as typed. An exact version is never silently replaced by another one.

## Configuration

| Where | What |
|---|---|
| `KWIK_HOME` | Store and state location. Default `~/.kwik`. |
| `KWIK_REGISTRY` | Registry URL. Default `https://registry.npmjs.org`. |
| `KWIK_NODE_DIST` | Where Node.js runtimes are downloaded from. Default `https://nodejs.org/dist`. |
| `~/.kwik/config.yaml` | `registry: <url>` |
| `<project>/kwik.yaml` | `name`, `runtime.node` (used by `kwik run`, `kwik exec`), `packages.manager`, optional `packages.registry`, `guardian.enabled` (recorded, unused in v0.1) |

Precedence for the registry: `--registry`, then `kwik.yaml`, then `KWIK_REGISTRY` and `~/.kwik/config.yaml`, then the default. Registry URLs that contain credentials are rejected. Credentials never belong in project files.

## Layout on disk

```text
~/.kwik/
  store/npm/<name>/<version>/          package contents, files read-only
  store/.meta/npm/<name>/<version>.json
  runtimes/node/<version>/             Node.js runtimes (kwik runtime install)
  environments/<hash>.json             which project uses which packages (for kwik clean)
<project>/
  package.json                         canonical
  kwik.yaml                            optional Kwik settings
  kwik.lock                            what was resolved, per node_modules path
  node_modules/                        real directories, hard-linked from the store
  node_modules/.kwik-state.json        what Kwik placed, so reinstalls are incremental
```

## Safety

- Downloads are verified against the registry's SRI hash (sha512, sha256 or sha1) while streaming. A mismatch discards the download and installs nothing.
- Tarball extraction rejects path traversal, absolute paths, backslashes, symlinks, hard links, devices, duplicates and oversized archives.
- Package names and store keys are validated so nothing can escape the store.
- The store is immutable: existing packages are never replaced, files are read-only, and `store_id` (a tree hash) in `kwik.lock` is checked on reuse.
- Lifecycle scripts of installed packages (`postinstall` and friends) are **not run**. Your own project scripts run only when you run `kwik run`.
- Node.js runtimes are verified against the SHA-256 list published beside them and unpacked with the same hardened rules as packages.

## Known limitations (v0.1)

See [../docs/kwik/limitations.md](../docs/kwik/limitations.md). In short: npm registry only, public packages only, no `pnpm-lock.yaml` or `yarn.lock` import, no git, file, workspace or alias dependencies, no package lifecycle scripts, peer dependencies are not installed, no daemon.

## Development

```bash
make test       # go test -race ./...
make vet
make fmt
```

Tests run against an in-memory fake npm registry, so they need no network. One test uses a real `node` binary if it is on your PATH.

See the repository [docs](../docs/README.md) and [CHANGELOG](../CHANGELOG.md).
