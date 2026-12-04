# Kwik security

| Threat | Defense |
|---|---|
| Tampered or corrupted download | SRI hash (sha512, sha256, sha1) checked while streaming and after draining the whole body. Mismatch discards the download. Nothing is installed or locked from it. |
| Archive path traversal, absolute paths, backslashes | Rejected with `unsafe_archive` before any byte is written outside the staging directory. |
| Symlinks, hard links, devices, FIFOs in a tarball | Rejected. Only regular files and directories are extracted. |
| Duplicate entries, archive bombs | Duplicates rejected. Limits on file count (100,000) and total bytes (2 GiB). |
| Malicious package names | Names and versions are validated against strict patterns before touching any path (`../x`, `a/b`, `..` are refused). |
| Silent version substitution | An exact request that does not exist fails with `version_not_found`. Kwik never installs a different version. |
| Store corruption by a project | Store files are read-only, and the store never replaces an existing package. |
| Lockfile and store drift | `store_id` in `kwik.lock` must match the stored content. |
| Credential leakage | Registry URLs containing credentials are rejected. Credentials are never read from, written to or logged in project files. Error output does not echo registry URLs with secrets. |
| Unsafe `bin` entries | Bin names and targets are validated. Links must stay inside the package. |

## Lifecycle scripts

Kwik v0.1 does **not** run `preinstall`, `install` or `postinstall` scripts. This removes a whole class of supply-chain attacks, but packages that need a build step (some native add-ons) will not work until that step is run by you.

## Private registries

v0.1 supports public registries only. Authenticated registry support will read tokens from user-level configuration, never from a project.
