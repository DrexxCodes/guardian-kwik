# Kwik

**Developed by Drexx Technologies**

## What Kwik does

Kwik installs the packages your Node.js projects need, faster and with far less disk space than usual. A package is downloaded once per computer, checked for tampering, and then shared by every project that uses it.

- **A normal project stays a normal project.** Your `package.json` is still the source of truth and `node_modules` looks exactly like npm's. Node, editors, build tools and hosting services need to know nothing about Kwik.
- **Fast repeat installs.** Packages you already have are linked in, not downloaded again. Installs work offline for anything already stored.
- **Reproducible.** `kwik.lock` records exactly what was installed, so a teammate or a build server gets the same result.
- **Safe by default.** Downloads are verified against the registry checksum. Install scripts from packages are not run.
- **Run your project.** `kwik run` runs your package.json scripts, and `kwik runtime` can download and manage the Node.js version your project uses.

## What gets installed

| Part | What it is |
|---|---|
| `kwik` | The Kwik command line tool. |

Kwik does not need Node.js to install packages. You only need Node.js to run your code (Kwik can download it for you).

## Requirements

- Windows 10 or 11 (64-bit Intel/AMD or ARM64).
- About 10 MB for the program. The package store grows as you use it (default `%USERPROFILE%\.kwik`).
- Internet access the first time you install a package or runtime.

## After installing

Open a new terminal (so the updated PATH is picked up) and go to your project folder:

```
kwik init
kwik add react
kwik add -D typescript
kwik install
kwik run build
```

Handy commands:

| Command | What it does |
|---|---|
| `kwik install` | Make `node_modules` match `package.json` |
| `kwik install --ci` | Strict install from the lock file, for build servers |
| `kwik install --offline` | Use only packages already on this computer |
| `kwik add <package>` | Add a dependency (`-D` for dev dependencies) |
| `kwik remove <package>` | Remove a dependency |
| `kwik run <script>` | Run a script from package.json |
| `kwik exec <command>` | Run a command from node_modules\.bin |
| `kwik runtime install lts` | Download Node.js (verified) |
| `kwik runtime use 22` | Make this project use Node.js 22 |
| `kwik list` | Show dependencies, locked and installed versions |
| `kwik clean` | Free disk space used by packages no project needs |

Commit `package.json` and `kwik.lock`. Do not commit `node_modules`.

## Good to know

- Install scripts (`postinstall` and similar) are not run. A few packages that must compile code during install will need that step done manually.
- Only public npm packages are supported in this version.
- Files inside `node_modules` are shared and read-only. To patch a dependency, copy it out instead of editing it in place.

## Uninstalling

Use **Settings, Apps** (or the Start Menu Uninstall shortcut). Your package store and runtimes in `%USERPROFILE%\.kwik` are kept. Delete that folder to reclaim the space. Your projects keep working because their `node_modules` are ordinary files.
