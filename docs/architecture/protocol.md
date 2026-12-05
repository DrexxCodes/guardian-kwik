# Protocol

`pkg/protocol.Client` is the transport independent interface the application layer uses. `pkg/client` implements it over HTTP. Future transports (unix sockets, QUIC, WebSocket) implement the same interface.

## HTTP API v1
```text
GET    /v1/health                           public
POST   /v1/auth/login                       public
POST   /v1/auth/logout
GET    /v1/auth/me
GET    /v1/projects            POST /v1/projects
GET    /v1/projects/{id}       DELETE /v1/projects/{id}      (id or slug)
GET    /v1/projects/{id}/snapshots          POST create snapshot
GET    /v1/projects/{id}/snapshots/{version}  ("latest" allowed; sub_... reads a contribution)
POST   /v1/projects/{id}/submissions        GET list (?all=1)       contributor push / creator review
GET    /v1/submissions/{id}                 POST /v1/submissions/{id}/dismiss
GET    /v1/projects/{id}/bumped (?all=1)    POST /v1/projects/{id}/bumped/{ref}/restore
DELETE /v1/snapshots/{id}
GET    /v1/snapshots/{id}/manifest
GET    /v1/snapshots/{id}/archive
POST   /v1/objects/missing                  {hashes:[...]} -> {missing:[...]}
HEAD|GET|PUT /v1/objects/{hash}
HEAD|PUT /v1/archives/{hash}
GET|POST /v1/machines
```
Errors: `{"error":{"code":"...","message":"..."}}`. Codes map to `pkg/gerr` sentinels so clients can use `errors.Is`.

Statuses: 400 invalid input, manifest, integrity or unsafe archive; 401 authentication; 403 permission; 404 not found; 409 exists; 413 too large; 503 storage.

Any breaking change requires `/v2`.
