# Security

Developed by Drexx Technologies.

## Reporting

Report vulnerabilities privately to the maintainers. Do not open public issues for security problems.

## Model summary

- Authentication: username and password, PBKDF2-HMAC-SHA256 (600,000 iterations by default), constant time verification, equalized timing for unknown users. Session tokens are 256 bit random values, stored server side only as SHA-256 hashes, valid 30 days, revocable by logout.
- Authorization: one `Authorizer` (`internal/auth/authz.go`). Two roles per project: creator (`ctor`, whoever made it) and contributor (`ctbr`, everyone else). Only the creator publishes versions, approves contributions, uses `--force` or restores bumped versions; contributors can read everything and submit for review. Server admins act as creator everywhere. See docs/guardian/authorization.md.
- Secrets: never snapshotted by default (`.env`, `.env.*`, `*.pem`, `*.key`, `*.p12`, `*.pfx`, SSH keys, `credentials*`, `.netrc`, `.pgpass`). `.env.example` style files are allowed. Override with `--include-secrets`, which prints a warning.
- Credentials: `~/.guardian/credentials/*.json` mode 0600 in a 0700 directory. Project config files contain no secrets by construction.
- Archives: validated before any write, extracted to staging, verified against the manifest, then installed. Rejects `..`, absolute paths, backslashes, drive letters, symlinks, devices, FIFOs, duplicate names, and strips setuid/setgid/sticky bits.
- Integrity: SHA-256 checked on upload, after download, and before install. The server computes manifest hashes itself.
- Immutability: snapshots have no update path in the repository interface. Objects are write-once. A forced push never destroys a version: the old one is kept as a bumped version and can be restored. Contributions and bumped versions live in their own stores, so the snapshot store stays immutable.

## Known limits in v0.1

- Plain HTTP on the LAN. Put Guardian behind a TLS reverse proxy for anything untrusted, and set `tls.verify: true` (default) on clients.
- No login rate limiting yet. Use network controls.
- Every signed-in user can read every project (they are all at least contributors). Projects are not private from other accounts on the same server; use separate servers for separate audiences.
- Object reads are capability based (hash knowledge plus read rights on some project), not per project.
- Audit log is stored in the metadata store with no tamper protection.
