# Kwik runtime management

Kwik can download Node.js and run your project with it, so every machine uses the same version.

```bash
kwik runtime install 22        # newest 22.x for this platform
kwik runtime install lts       # newest long-term-support release
kwik runtime install 22.11.0   # an exact version
kwik runtime list              # installed runtimes (marks the one this project uses)
kwik runtime use 22            # save runtime.node in kwik.yaml for this project
kwik runtime remove 22.11.0
```

`kwik init --node 22` writes the same setting when creating a project.

## How a runtime is chosen

`kwik.yaml` holds `runtime.node` (for example `22` or `22.11.0`). When you run `kwik run` or `kwik exec`, Kwik finds the highest **installed** version that matches and puts it first on `PATH`, after the project's `node_modules/.bin`.

| Situation | Result |
|---|---|
| `runtime.node` set and installed | That Node is used |
| `runtime.node` set, not installed | Fails with `runtime_not_installed` and tells you the install command. Kwik never downloads silently. |
| `runtime.node` not set | Whatever `node` is already on your PATH |

`kwik runtime use lts` records the concrete installed version, so the project stays reproducible.

## Where runtimes live

`~/.kwik/runtimes/node/<version>/`. On Windows `node.exe` is in the version folder, on macOS and Linux in `bin/`.

## Downloads

Kwik reads `index.json` from the distribution (default `https://nodejs.org/dist`, override with `KWIK_NODE_DIST`), picks a release with a build for your OS and CPU, downloads the archive and checks its SHA-256 against `SHASUMS256.txt` published beside it. A mismatch deletes the download and installs nothing.

Archives are unpacked into a staging folder first with these rules, then moved into place in one step:

- No absolute paths, `..`, backslashes or NUL bytes.
- Symlinks are allowed only when relative and staying inside the runtime (Node ships `npm` and `npx` this way). Nothing may be written through a symlink.
- Hard links, devices and duplicate entries are rejected. File count and size are limited.

## Running things

```bash
kwik run build                  # package.json script, with pre/post scripts
kwik run test -- --watch        # everything after -- goes to the script
kwik exec tsc --version         # a binary, not a script
kwik exec node app.js           # the project's Node
```

Scripts run through `sh -c` (macOS and Linux) or `cmd.exe` (Windows), like npm. The environment includes `npm_lifecycle_event`, `npm_package_name`, `npm_package_version` and `KWIK_SCRIPT`. The exit code of the script becomes Kwik's exit code. Pressing Ctrl+C asks the script to stop first and forces it after five seconds.
