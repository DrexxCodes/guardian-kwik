# Authentication

Create accounts with `guardian-server admin create <name>` (a server operator, who acts as creator on every project) or `guardian-server user create <name>` (a regular account; a contributor on projects it did not create). See [authorization](authorization.md). `gdrn login` exchanges username and password for a token (30 day lifetime). Tokens are sent as `Authorization: Bearer`. Server stores only SHA-256 token hashes. Passwords use PBKDF2-HMAC-SHA256. The client stores tokens at `~/.guardian/credentials/<server>.json` (0600). For CI set `GUARDIAN_TOKEN`.
