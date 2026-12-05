# Guardian architecture

## Push
```text
scan -> hash files -> manifest -> manifest hash -> zipex archive -> archive hash   (local, offline capable)
POST /v1/objects/missing  -> upload only missing objects (streamed from the immutable local archive)
HEAD/PUT /v1/archives/{hash}
POST /v1/projects/{id}/snapshots   (server re-verifies objects, archive and manifest, computes manifest hash itself)
```

## Pull / restore
```text
GET snapshot metadata -> GET manifest (hash checked) -> GET archive (hash checked while streaming)
-> hardened extract into .guardian/tmp/restore-*/ -> verify tree equals manifest
-> detect local conflicts -> confirm -> install by rename
```

## Services
Handlers only decode, call a service and encode. All role checks go through `auth.Authorizer`: two roles, creator (the project's owner, or a server admin) and contributor (everyone else). `projects.Service.Resolve` resolves a project and checks an action in one step.

## Immutability
Immutable: snapshots, objects, archives. Mutable: project metadata, machine last-seen, and the review state in their own stores: submissions (pending, approved, dismissed) and bumped versions (replaced by `--force`, possibly restored). `SnapshotRepository` has no update method, and stores refuse to overwrite existing content. A forced push moves the old snapshot into the bumped store before the new one takes its name, and puts it back if anything fails.
