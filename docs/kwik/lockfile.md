# kwik.lock

Deterministic JSON, keyed by `node_modules` path.

```json
{
  "lock_version": 1,
  "packages": {
    "npm": {
      "react": {
        "version": "18.3.1",
        "integrity": "sha512-...",
        "store_id": "sha256:...",
        "source": "npm",
        "resolved": "https://registry.npmjs.org/react/-/react-18.3.1.tgz",
        "dependencies": { "loose-envify": "^1.1.0" }
      },
      "b/node_modules/c": { "version": "2.1.0" }
    }
  }
}
```

A key such as `b/node_modules/c` means "`c` installed inside `b`", exactly where Node will look for it. The same name can therefore appear at several paths with different versions.

## How installs use it

Kwik resolves with a *prior*: the entries from `kwik.lock`, or from `package-lock.json` if there is no `kwik.lock`. For each dependency, if the prior entry at the same path still satisfies the range in `package.json`, it is reused without contacting the registry. Anything else is resolved fresh. The tree is always built from the root dependencies, so entries that are no longer reachable disappear from the lock and from `node_modules`.

| Situation | Result |
|---|---|
| lock satisfies `package.json` | no registry requests, only missing tarballs are downloaded |
| `package.json` changed | only the affected packages are resolved |
| `--ci` and anything needs resolving | fails with `lock_out_of_date` |
| `--ci` and no lock at all | fails with `lock_out_of_date` |
| `pnpm-lock.yaml`, `yarn.lock` | ignored in v0.1 |

## Placement rules

A dependency is satisfied by the nearest `node_modules` going up the tree that holds a compatible version. Otherwise it is placed as high as possible without being shadowed by an incompatible copy, and nested under its parent when it cannot go higher. This is the same lookup Node uses at runtime, which is why the result works with every tool.

## `kwik.yaml`

Optional and secret-free:

```yaml
name: my-project
runtime:
  node: "22"
packages:
  manager: kwik
  registry: https://registry.example.com
guardian:
  enabled: false
```
