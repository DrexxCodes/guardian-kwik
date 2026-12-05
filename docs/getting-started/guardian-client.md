# Guardian client (gdrn)

```bash
gdrn init                         # .guardian/config.yaml, .guardian/project.yaml, .guardianignore
gdrn connect guardian.local       # bare host gets http:// and port 8787
gdrn login                        # prompt, or GUARDIAN_USER + GUARDIAN_PASSWORD, or --password-stdin
gdrn push --version 1.0.0
gdrn status
gdrn diff                         # what changed since the latest snapshot
gdrn diff --zip ../changes.zip  # ...and zip the added and modified files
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

## Local files and `gdrn clean`

Guardian keeps its working files in `.guardian/` inside your project. It is never snapshotted or pushed.

| Path | What it is | Safe to delete? |
|---|---|---|
| `.guardian/project.yaml` | Links this folder to its project | No |
| `.guardian/snapshots/<hash>/` | The zip, manifest and notes of each snapshot `gdrn push` or `gdrn snapshot` built | Yes: rebuilt when needed |
| `.guardian/tmp/` | Staging for a push or pull in progress. Pulled zips are deleted when the pull ends | Only leftovers of a crash |

The snapshot folders add up (one full zip per push). To free the space:

```bash
gdrn clean --dry-run       # list what would go and how big it is
gdrn clean                 # asks first
gdrn clean --keep 2        # keep the 2 newest archives
gdrn clean --yes           # no question (scripts)
```

`clean` removes only those two kinds of rebuildable files. It never touches your project files, `project.yaml`, anything on the server, or symbolic links, and it leaves temp items younger than an hour alone because a push or pull that is still running may be using them. Do not run it while a push is running. See [clean](../guardian/clean.md).

## Offline
`gdrn snapshot` works without a server. Push later. `gdrn status` also runs offline but cannot count local changes, and `gdrn diff` needs the server because it compares with a snapshot's manifest. See [diff](../guardian/diff.md).

## Restore safety
Restore and pull never silently overwrite modified files. You see the list and must confirm, or pass `--force`. Local files not in the snapshot are never deleted.
