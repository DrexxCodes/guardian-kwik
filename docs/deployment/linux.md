# Linux

```bash
make build && sudo install bin/guardian-server bin/gdrn /usr/local/bin/
sudo useradd -r -m -d /var/lib/guardian guardian
```
Example systemd unit:
```ini
[Service]
User=guardian
Environment=GUARDIAN_ADDR=:8787 GUARDIAN_DATA=/var/lib/guardian/data
ExecStart=/usr/local/bin/guardian-server
Restart=on-failure
```
## Backup
Back up `GUARDIAN_DATA` as a whole (metadata, objects, archives) plus your service configuration. Restoring metadata alone would lose source artifacts. Stop the server or snapshot the filesystem for a consistent copy.
