# Guardian client (gdrn)

```bash
gdrn init                         # .guardian/config.yaml, .guardian/project.yaml, .guardianignore
gdrn connect guardian.local       # bare host gets http:// and port 8787
gdrn login                        # prompt, or GUARDIAN_USER + GUARDIAN_PASSWORD, or --password-stdin
gdrn push --version 1.0.0
gdrn status
gdrn pull my-project@1.0.0
gdrn restore 1.0.0
```

## Configuration
| File | Purpose |
|---|---|
| `~/.guardian/config.yaml` | `server:` and `tls: verify:` |
| `~/.guardian/credentials/<server>.json` | token, mode 0600 |
| `~/.guardian/machines/<server>.json` | registered machine id |
| `<project>/.guardian/config.yaml` | `guardian: server:` and `project:` (no secrets) |
| `<project>/.guardian/project.yaml` | `name:` and `id:` |
| `<project>/.guardianignore` | ignore rules |

Server resolution order: `GUARDIAN_SERVER`, project config, global config. Token: `GUARDIAN_TOKEN`, then stored credentials.

## Offline
`gdrn snapshot` and `gdrn status` work without a server. Push later.

## Restore safety
Restore and pull never silently overwrite modified files. You see the list and must confirm, or pass `--force`. Local files not in the snapshot are never deleted.
