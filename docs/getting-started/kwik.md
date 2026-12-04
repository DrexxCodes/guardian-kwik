# Getting started with Kwik

Kwik builds a normal `node_modules` from one shared, immutable package store. Your project stays a normal project: `package.json` is canonical and nothing in it needs Kwik to run.

## Build

```bash
cd kwik
make build          # bin/kwik
```

## First project

```bash
cd my-project
kwik init           # kwik.yaml, plus package.json if missing
kwik add react
kwik add -D typescript
kwik install
```

Commit `package.json` and `kwik.lock`. Do not commit `node_modules`.

## Run your project

```bash
kwik init --node 22          # pin Node.js 22 in kwik.yaml (optional)
kwik runtime install 22      # download and verify it once per machine
kwik run build               # package.json script with the right Node and node_modules/.bin
kwik run test -- --watch     # arguments after -- go to the script
kwik exec tsc --version      # run a binary directly
kwik remove left-pad         # drop a dependency and prune node_modules
```

See [runtime management](../kwik/runtime.md).

## Existing npm project

```bash
cd existing-project
kwik install
```

If there is no `kwik.lock`, Kwik uses `package-lock.json` (lockfileVersion 2 or 3) as the source of exact versions, so the result matches what npm installed. It then writes `kwik.lock`. Your `package-lock.json` is never modified or deleted.

## Working offline

```bash
kwik install --offline        # only what is already in the store
kwik link lodash              # add a stored package without the network
kwik link lodash@4.17.21      # exact version: asks before downloading if missing
```

## In CI

```bash
kwik install --ci
```

`--ci` never resolves new versions. If `package.json` asks for something `kwik.lock` does not satisfy, it fails with `lock_out_of_date`. It does not write `kwik.lock`.

## Housekeeping

```bash
kwik list              # direct dependencies, locked and installed
kwik list --store      # shared store contents
kwik clean --dry-run   # what garbage collection would remove
kwik clean
```

`kwik clean` keeps every package that a still-existing project uses. Projects whose `package.json` is gone are forgotten. Because `node_modules` uses hard links, removing a package from the store never breaks an installed project.

## JSON output

Every command takes `--json`. Errors are `{"error":{"code":"...","message":"..."}}` with a stable `code`, for example `package_not_found`, `version_not_found`, `integrity_mismatch`, `lock_out_of_date`, `not_in_store`, `offline`.

Exit codes: `0` success, `1` failure, `2` usage error.

See also: [package store](../kwik/package-store.md), [lockfile](../kwik/lockfile.md), [security](../kwik/security.md), [limitations](../kwik/limitations.md).
