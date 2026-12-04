# Kwik architecture

Standalone Go module `kwik/`, stdlib only, no dependency on Guardian.

```text
cmd/kwik            main
internal/cli        flags, rendering, exit codes, hints
internal/app        init, install, add, remove, link, run, exec, runtime, list, clean (use cases)
internal/resolver   hoisted tree, optional deps, prior lock reuse
internal/installer  parallel fetch, verify, extract, put in store
internal/materialize node_modules from the store, .bin, incremental state
internal/registry   Registry interface: NPM, StoreRegistry, Chain, Offline
internal/store      PackageStore interface, filesystem store, tarball extraction, SRI verifier
internal/nodert     Node.js runtimes: resolve, verify, safe extract
internal/lockfile   kwik.lock, kwik.yaml
internal/node       package.json (order preserving), package-lock.json reader
internal/semver     npm semver and ranges
internal/config     KWIK_HOME, registry
internal/kerr       typed errors with stable codes
internal/yamlmini   tiny YAML subset for kwik.yaml
internal/testutil/fakenpm   in-memory npm registry for tests
internal/testutil/fakedist  in-memory Node.js distribution for tests
```

Dependencies point inward: `cli -> app -> {resolver, installer, materialize} -> {registry, store, lockfile, node}`. The registry and store are interfaces, so a Guardian-backed registry or another store can be added without touching callers.

## Install pipeline

```text
package.json ──► prior lock (kwik.lock or package-lock.json)
      │
      ▼
 resolver ── Registry.Resolve (only for what the prior cannot satisfy)
      │      result: path-keyed tree
      ▼
 installer ── store hit? reuse : Registry.Download ► verify SRI ► safe extract ► tree id ► Put
      │      (4 workers, first error cancels the rest)
      ▼
 kwik.lock written (not with --ci)
      ▼
 materialize ── per package: build in temp dir, hard link files, rename into place
               prune what Kwik placed earlier and is no longer wanted, relink .bin, write state
      ▼
 environment record in ~/.kwik/environments
```

## Mode wiring

| Mode | Resolver registry | Download registry |
|---|---|---|
| default | NPM | NPM |
| `--offline` | StoreRegistry | Offline (always errors) |
| `--ci` | Offline with `lock_out_of_date` | NPM |

## Error handling

All failures are `kerr` sentinels wrapped with detail. `kerr.Code` gives a stable machine code used in `--json` output and by the CLI to print a helpful hint.

Decisions: [ADR 0007](decisions/0007-hardlinked-node-modules.md), [ADR 0008](decisions/0008-lock-as-prior.md).
