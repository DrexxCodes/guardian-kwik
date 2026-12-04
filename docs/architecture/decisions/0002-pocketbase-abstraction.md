# 0002 Metadata behind repository interfaces
Status: accepted. Services depend on `internal/repository` interfaces. v0.1 ships an atomic JSON file store because the build environment had no network for PocketBase. A PocketBase adapter implements the same interfaces (plan in docs/storage/pocketbase.md). Domain, record and DTO types are separate.
