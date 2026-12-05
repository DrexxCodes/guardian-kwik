# Docker

```bash
docker compose up -d --build
docker compose exec guardian /usr/local/bin/guardian-server --data /data admin create jerry
docker compose exec guardian /usr/local/bin/guardian-server --data /data user create alice   # a teammate
```
The image is distroless and runs as non-root. The `guardian-data` volume holds metadata, objects and archives and must be persisted and backed up as one unit. Port 8787 serves plain HTTP: place a TLS reverse proxy in front for anything beyond a trusted LAN. Note that distroless has no shell, so run admin commands as shown.
