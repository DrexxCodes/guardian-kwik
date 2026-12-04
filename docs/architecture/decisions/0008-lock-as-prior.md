# 0008 The lockfile is a prior for resolution, not a separate install path

Status: accepted

## Context
Kwik needs normal installs, strict `--ci` installs, offline installs and imports from `package-lock.json`. Separate code paths for each would drift apart.

## Decision
There is one pipeline: resolve the tree from the root dependencies in `package.json`, where each lookup first consults a *prior* (`kwik.lock`, else `package-lock.json`) and only asks the registry when the prior entry at that path does not satisfy the range. The mode only changes which registry the resolver and installer get: real, store-only, or a registry that always fails.

## Consequences
- `--ci` is "resolve with a registry that refuses", so it fails with `lock_out_of_date` exactly when the lock no longer satisfies `package.json`.
- Removed dependencies disappear from the lock and `node_modules` automatically, because the tree is built from the roots.
- `kwik add` changes only what it must: unrelated locked versions stay put.
- Importing npm's lock needs only a converter to the same entry shape.
