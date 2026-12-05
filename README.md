# The Guardian + Kwik

**Developed by Drexx Technologies**

Two independent developer infrastructure products:

- **Guardian** is a local-first code preservation and snapshot server. Developers push immutable, content-addressed project snapshots to a self-hosted server over a LAN and pull exact states back.
- **Kwik** is a local dependency manager with one shared immutable package store for many projects. It builds a completely conventional `node_modules` and leaves `package.json` canonical. See [kwik/README.md](kwik/README.md).

They are separate modules. Guardian never depends on Kwik, and Kwik never depends on Guardian. Together they let a project move between machines with very little friction.

> A normal project must remain a normal project.

## Status

This release (v0.3.0) contains:

- **Guardian v0.1.0**: PRD phases 1 to 4, plus login and machine registration.
- **Kwik v0.2.0**: package store, npm registry, `init`, `install`, `add`, `remove`, `link`, `run`, `exec`, `runtime` (Node.js management), `list` and `clean`.
- **Windows installer** that installs Guardian, Kwik, or both. See the [installation guide](#installation-guide).

Still planned: mDNS discovery, Guardian packages, tags, GC, the Guardian and Kwik integration, Kwik View, package lifecycle scripts and workspaces (see Roadmap).

## Architecture in one picture

```text
gdrn (CLI)  ->  app layer  ->  protocol.Client (interface)  ->  HTTP client
                                                                    |
                                                              Guardian server
                    API handlers -> services -> repository interfaces -> JSON store (PocketBase later)
                                            -> ObjectStore / ArtifactStore interfaces -> filesystem
```

Rules are in [docs/development/architecture-rules.md](docs/development/architecture-rules.md).

## Installation guide

There are two ways to install. Most people on Windows want **Option A**.

### Option A: the Windows installer

Download `GuardianKwik-Setup-<version>.exe` (or build it, see [installer/README.md](installer/README.md)) and run it.

1. Run the installer. If Windows SmartScreen warns about an unknown publisher, click **More info**, then **Run anyway** (the installer is unsigned until you sign it).
2. Choose to install for all users (administrator) or just yourself.
3. **Select Components**: pick **Guardian**, **Kwik**, or both. Guardian has an optional **Guardian Server** tick for the PC that will store snapshots.
4. **About Guardian** and **About Kwik** pages explain what each product does and what will be installed. Click **Install Guardian** / **Install Kwik** to confirm each one and move on.
5. **Additional tasks**: add to PATH (recommended), open the firewall for the Guardian server (optional, admin), download a Node.js runtime for Kwik (optional).
6. **Ready to Install** page: click **Install**. This performs the actual installation.
7. Open a **new** terminal and check `gdrn --version` and `kwik --version`.

Silent install, upgrading, uninstalling, install locations and troubleshooting are all covered in [installer/README.md](installer/README.md). The short version of what the installer puts where:

| What | Where |
|---|---|
| Programs | `C:\Program Files\Drexx Technologies\Guardian and Kwik\` (or your user profile for a current-user install) |
| Guardian server data | `%LOCALAPPDATA%\Guardian\data` |
| Kwik package store and Node runtimes | `%USERPROFILE%\.kwik` |

Uninstalling removes the programs, PATH entries and firewall rule, and keeps the two data folders above so no backup is lost by accident.

### Option B: build from source (Windows, macOS, Linux)

Requires Go 1.24 or newer. There are no other dependencies.

```bash
git clone <your repository url> guardian-kwik
cd guardian-kwik

# Guardian: builds bin/gdrn and bin/guardian-server
cd guardian && make build && cd ..

# Kwik: builds bin/kwik
cd kwik && make build && cd ..
```

Without `make` (for example in plain PowerShell):

```powershell
cd guardian
go build -o bin\gdrn.exe .\cmd\gdrn
go build -o bin\guardian-server.exe .\cmd\guardian-server
cd ..\kwik
go build -o bin\kwik.exe .\cmd\kwik
```

Put the `bin` folders on your PATH, or run `make install` in each module to use `go install` (binaries land in `%GOPATH%\bin`, usually `%USERPROFILE%\go\bin`).

Verify:

```bash
gdrn --version
guardian-server --version
kwik --version
make test        # in guardian/ and kwik/, optional
```

To cross-compile for another system, set `GOOS` and `GOARCH`, for example `GOOS=windows GOARCH=amd64 go build ./cmd/kwik`, or run `make release` in either module.

### After installing

- **Guardian**: see [Guardian server](docs/getting-started/guardian-server.md) and [Guardian client](docs/getting-started/guardian-client.md), or the plain-language [guardian/INSTALL.md](guardian/INSTALL.md).
- **Kwik**: see [Getting started with Kwik](docs/getting-started/kwik.md), or [kwik/INSTALL.md](kwik/INSTALL.md).

### Troubleshooting installs

| Problem | Fix |
|---|---|
| `gdrn` or `kwik` is not recognized | Open a new terminal. Check the install folder is on PATH. |
| SmartScreen or antivirus warns about the installer | The installer is unsigned. See the signing section of [installer/README.md](installer/README.md). |
| `go: unknown directive` or "requires go 1.24" | Install Go 1.24 or newer. |
| Port 8787 is in use | Start the server with `GUARDIAN_ADDR=:9000` (or `--addr :9000`). |
| Other PCs cannot reach the server | Allow TCP 8787 through the firewall and use the server PC's name or IP. Do not expose the server to the internet. |

## Kwik in 30 seconds

```bash
cd my-project
kwik init --node 22        # kwik.yaml, pins Node.js 22 for this project
kwik runtime install 22    # download and verify Node.js 22 (once per machine)
kwik add react             # ^18.x written to package.json, installed into node_modules
kwik run build             # runs the "build" script with the right Node and node_modules/.bin
kwik install --ci          # strict lockfile install for CI
kwik link lodash           # add from the local store, no network
kwik clean --dry-run       # see what garbage collection would remove
```

Full guide: [docs/getting-started/kwik.md](docs/getting-started/kwik.md).

## First Guardian server

```bash
guardian-server admin create jerry        # server operator; prompts for a password (or GUARDIAN_ADMIN_PASSWORD)
guardian-server user create alice         # a teammate (or GUARDIAN_USER_PASSWORD)
guardian-server --addr :8787 --data ./guardian-data
```

Or with Docker: `docker compose up -d` (see [docs/deployment/docker.md](docs/deployment/docker.md)).

## First developer setup

```bash
cd my-project
gdrn init                      # creates .guardian/ and .guardianignore
gdrn connect guardian.local    # or http://192.168.1.20:8787
gdrn login
gdrn push --version 1.0.0
```

On another machine:

```bash
gdrn connect guardian.local && gdrn login
gdrn projects list
gdrn pull my-project@1.0.0     # extracts into ./my-project
```

## Creator and contributor

Every project has two roles. The **creator** (`ctor`) is whoever made the project by pushing it first. Everyone else on the server is a **contributor** (`ctbr`): they can read and pull everything, but their pushes do not become versions. They wait for the creator.

```bash
# contributor
gdrn push -m "Fix the login bug"        # Submitted for review as contribution #1

# creator
gdrn pending                            # who sent what, and their message
gdrn pending pull 1                     # download it to review
gdrn push --version 1.1.0 --approve 1   # accept: push it back as a version
gdrn pending dismiss 1                  # or decline
```

Server admins (`admin create`) act as creator everywhere. Details: [docs/guardian/authorization.md](docs/guardian/authorization.md) and [docs/guardian/contributions.md](docs/guardian/contributions.md).

## Versions, channels and `--force`

```bash
gdrn push --version 1.0.7 --alpha       # 1.0.7-alpha
gdrn push --version 1.0.7 --beta        # 1.0.7-beta
gdrn push --version 1.0.7 --rc          # 1.0.7-rc
gdrn push --version 1.0.7 --prime       # 1.0.7, the stable release
gdrn push --version 1.0.7               # already taken? you get 1.0.7-a, then -b, ...
gdrn push --version 1.0.7 --force       # replace it; the old one is kept
gdrn bumped                             # list replaced versions
gdrn bumped restore 1                   # bring one back as 1.0.7-a (or --version V)
```

Details: [docs/guardian/versions.md](docs/guardian/versions.md).

## See what changed

```bash
gdrn diff                           # A/M/D list against the latest snapshot
gdrn diff 1.0.0                     # compare with an older version instead
gdrn diff --zip ../changes.zip      # also zip the added and modified files
```

```text
Comparing with my-project@1.0.0

  A  src/new.ts   4 B
  M  src/main.ts  4 B
  D  old.txt

1 added, 1 modified, 1 removed
```

`A` is a new file (green in a terminal), `M` a file whose contents changed (yellow; compared by SHA-256, not by date) and `D` a file that was in the snapshot but is gone (red). The zip holds only the `A` and `M` files at their project paths, so you can unzip it over another copy of the project. Deleted files cannot be put in a zip, so they are listed but left out. `diff` needs the server (it fetches the snapshot's manifest) and uses the same ignore rules and secret guard as `push`. There is deliberately no `--include-secrets` for `diff`. Write the zip outside the project, or `diff` will list it as a new file next time. Details: [docs/guardian/diff.md](docs/guardian/diff.md).

## Commands

| Command | What it does |
|---|---|
| `gdrn init [name]` | Create `.guardian/` and a default `.guardianignore` |
| `gdrn connect <host>` | Verify and save the server address |
| `gdrn login` / `logout` | Sign in (token stored privately in `~/.guardian/credentials`) |
| `gdrn status` | Project, connection, latest snapshot, local changes |
| `gdrn push [--version V] [-m MSG] [--alpha\|--beta\|--rc\|--prime] [--force] [--approve N]` | Creator: publish a version (a taken name becomes `V-a`, `V-b`, ...). Contributor: submit for review |
| `gdrn pending [show\|pull\|dismiss] [N]` | Contributions waiting for the creator, with their messages |
| `gdrn bumped [restore N [--version V]]` | Versions replaced by `push --force`, and bringing them back |
| `gdrn clean [--keep N] [--dry-run] [--yes]` | Free disk space: remove local snapshot archives and leftover temp files (they are rebuilt when needed) |
| `gdrn diff [version] [--zip FILE]` | List added, modified and removed files since a snapshot; optionally zip the changed files |
| `gdrn snapshot` | Local snapshot only (works offline) |
| `gdrn push [--version V]` | Snapshot, upload missing objects and archive, register |
| `gdrn pull [name@version]` | Download and extract safely |
| `gdrn restore <version>` | Restore into the current project, never silently overwriting |
| `gdrn projects list/create/delete` | Manage projects |
| `gdrn snapshots list/show/delete` | Inspect server snapshots |
| `gdrn machines list` | Your registered machines |
| `gdrn server start/status` | Run or check a server |

Every command accepts `--json`, `--quiet`, `--verbose`, `--no-color` and `--help`. Color is used only in a terminal and is off when `NO_COLOR` is set. Environment variables for CI: `GUARDIAN_SERVER`, `GUARDIAN_TOKEN`, `GUARDIAN_HOME`.

## Security (short version)

- Secrets (`.env`, `.env.*`, `*.pem`, `*.key`, SSH keys, credential files) are withheld from snapshots unless you pass `--include-secrets`.
- Passwords are stored as PBKDF2-SHA256 hashes. Session tokens are stored only as hashes on the server, and never printed.
- Archives are extracted into a staging directory with traversal, symlink, device file and permission hardening, then verified against the manifest before anything touches your project.
- Every object is verified by SHA-256 on upload, after download and before install.
- Plain HTTP is fine for a trusted LAN in v0.1. Use a TLS reverse proxy otherwise. See [SECURITY.md](SECURITY.md).

## Development

```bash
cd guardian
make test        # (in guardian/ or kwik/) unit, integration and end to end tests with the race detector
make smoke       # builds the real binaries and runs two developers against a real server
```

See [docs/development/](docs/development/).

## Documentation

Start at [docs/README.md](docs/README.md).

## Roadmap

1. Guardian core (done)
2. mDNS discovery, `gdrn tag`, `gdrn gc`, metrics endpoint
3. PocketBase repository adapter (see [docs/storage/pocketbase.md](docs/storage/pocketbase.md))
4. Kwik: package store, npm registry, run/exec, Node runtime management (done). Next: package lifecycle scripts, workspaces, registry auth, `pnpm`/`yarn` lock import, daemon
5. Guardian + Kwik integration, Kwik View
6. Runtime management, optional remote execution

## Author

Developed by Drexx Technologies.
