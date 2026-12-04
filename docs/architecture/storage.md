# Storage

Content addressing uses SHA-256 and `sha256:<hex>` strings. Files live at `sha256/<first 2 hex>/<remaining 62 hex>` so no directory holds millions of entries.

`ObjectStore` (file contents) and `ArtifactStore` (archives, later packages) are interfaces. Implementations: `FilesystemObjectStore`, `FilesystemArtifactStore`. S3 and MinIO can be added without touching services.

Write path: stream into `temporary/` while hashing, enforce size limit, compare to the expected hash, fsync, chmod, atomic rename. Identical content already present is kept (deduplication). Concurrent identical writes are safe.

Deduplication note: file objects are stored once across all snapshots and projects. Archives are stored once per distinct archive content. Pull uses the archive in v0.1.

Garbage collection (mark, grace period, delete) is planned, so deleting a snapshot or project removes metadata only.
