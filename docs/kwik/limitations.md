# Kwik v0.1 limitations

Kwik v0.1 is deliberately narrow. These are known gaps, not bugs.

- **Ecosystem:** npm registry packages only.
- **Auth:** public registries only. No `.npmrc` tokens.
- **Lockfile import:** `package-lock.json` v2 and v3 are read. `pnpm-lock.yaml`, `yarn.lock` and `package-lock.json` v1 are not.
- **Dependency kinds:** git, GitHub shorthand, `file:`, `link:`, `workspace:`, `npm:` aliases and URL specs fail with `unsupported_spec`.
- **Lifecycle scripts of packages:** never run. (`kwik run` does run your own project scripts.)
- **Peer dependencies:** not installed or checked.
- **Workspaces:** not supported.
- **Windows:** `node_modules` files are hard-linked (NTFS), and `.bin` entries are `.cmd` launchers instead of symlinks. This is cross-compiled and unit tested for Windows but has not been run on a real Windows machine yet. `kwik run` through `cmd.exe` rejects arguments that contain a double quote.
- **Optional dependencies:** skipped when the platform does not match or the package cannot be found. A warning is printed.
- **Runtimes:** Node.js only, from the official distribution (or a mirror via `KWIK_NODE_DIST`). Checksums come from the same server, so a compromised mirror is not detected. GPG signatures are not checked yet.
- **Not built yet:** daemon, Kwik View, Guardian integration, other runtimes (Python, Go).
- **Concurrency:** one install per project at a time. Concurrent installs in different projects are safe because the store is immutable and moved into place atomically.
