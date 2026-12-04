# Authentication

Create users with `guardian-server admin create <name>`. `gdrn login` exchanges username and password for a token (30 day lifetime). Tokens are sent as `Authorization: Bearer`. Server stores only SHA-256 token hashes. Passwords use PBKDF2-HMAC-SHA256. The client stores tokens at `~/.guardian/credentials/<server>.json` (0600). For CI set `GUARDIAN_TOKEN`.
