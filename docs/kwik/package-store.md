# Kwik package store

One store per machine, default `~/.kwik/store` (set `KWIK_HOME` to move it).

```text
store/npm/react/18.3.1/                 package files
store/npm/@scope/pkg/1.0.0/
store/.meta/npm/react/18.3.1.json       metadata
store/.tmp/                             staging for downloads in progress
```

## Metadata

Each package has a JSON record: name, version, registry `integrity`, `store_id`, source and resolved URL, dependency maps, `os` and `cpu` constraints, `bin` map, file count and total size.

`store_id` is `sha256:` over the sorted list of `path NUL exec-bit NUL file-sha256`. It identifies the exact content that was stored, independent of how the archive was compressed. `kwik.lock` records it, and a later install fails with `integrity_mismatch` if the store holds different content for the same version.

## Immutability

- `Put` never replaces an existing package. A second `Put` for the same name and version discards its staging directory.
- Stored files have their write bits removed.
- Packages are extracted into `store/.tmp/` first and moved in with a single rename, so a crash never leaves a half-written package that looks complete. A package counts as present only if both its files and its metadata exist.
- Extraction normalizes modes to `0644` or `0755`, and files named in `bin` are made executable.

## Sharing with projects

Project files are hard links to store files (or copies when linking is impossible, for example across filesystems). See [ADR 0007](../architecture/decisions/0007-hardlinked-node-modules.md).

Because the linked files are read-only, an editor that rewrites a file in place inside `node_modules` will get a permission error instead of silently changing every project that shares it. To patch a dependency, copy it or use a patch tool.

## Garbage collection

`kwik clean` computes the set of `(name, version)` pairs used by environment records in `~/.kwik/environments/` whose project still has a `package.json`, and removes the rest from the store. `--dry-run` only reports.

## Interface

The store is behind a `PackageStore` interface (`Has`, `Get`, `Put`, `Remove`, `List`, `Staging`). The filesystem implementation is the only one in v0.1. Other ecosystems get their own top-level folder next to `npm/`.
