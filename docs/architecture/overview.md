# Architecture overview

```text
cmd -> application -> domain -> interfaces -> infrastructure
```

| Layer | Packages |
|---|---|
| cmd | `cmd/gdrn`, `cmd/guardian-server` (wiring only) |
| application (client) | `internal/cli`, `internal/app` |
| application (server) | `internal/projects`, `internal/snapshots`, `internal/objects`, `internal/machines`, `internal/auth`, `internal/audit` |
| transport | `internal/api` (server), `pkg/client` (client), `pkg/protocol` (interface) |
| domain | `internal/domain`, `pkg/models` (wire DTOs and manifest format) |
| interfaces | `internal/repository`, `internal/storage` (ObjectStore, ArtifactStore) |
| infrastructure | `internal/repository/jsonstore`, filesystem stores in `internal/storage` |
| support | `pkg/hashing`, `pkg/gerr`, `internal/ignore`, `internal/zipex`, `internal/safepath`, `internal/config`, `internal/yamlmini`, `internal/ids` |

Only `internal/server` chooses concrete implementations.
