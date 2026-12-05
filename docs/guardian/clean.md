# Clean

`gdrn clean` frees disk space by removing local files that Guardian can rebuild.

```bash
gdrn clean [--keep N] [--dry-run] [--yes]
```

| Flag | Meaning |
|---|---|
| `--dry-run` | List what would be removed and how big it is. Removes nothing |
| `--keep N` | Keep the `N` newest local snapshot archives (default 0) |
| `--yes` | Do not ask for confirmation (for scripts). `--json` requires it, or `--dry-run`, because nobody can answer a question |

```text
Local files Guardian can rebuild in demo (.guardian)

  Snapshot archives      3    901.9 KB   (a push rebuilds them when needed)
  Leftover temp files    1         2 B   (older than an hour)

  archive  48fa80a7402a    300.6 KB  2026-12-04 19:37
  archive  85b52b386e44    300.6 KB  2026-12-04 19:37
  archive  49a9a7078aa2    300.6 KB  2026-12-04 19:37
  temp     restore-crashed       2 B  2026-12-04 16:37

Remove 4 item(s) and free 901.9 KB? [y/N]
```

## What it removes

1. **Snapshot archives**, the folders in `.guardian/snapshots/`. Every `gdrn push` and `gdrn snapshot` builds a full zip of the project there, so they add up. They are a local cache: the server keeps its own copy, and the next push rebuilds whatever it needs.
2. **Leftover temp files** in `.guardian/tmp/` that are more than an hour old. They are what a push or pull leaves behind if it was killed. A normal pull deletes its downloaded zip itself.

Each archive is removed as a whole folder. Even a half-finished removal (a file locked on Windows, say) is harmless: a folder without its archive is ignored and rebuilt.

## What it never touches

- Your project files and `.guardian/project.yaml` (the link to the project).
- Anything on the server: versions, contributions and bumped versions are not affected.
- Symbolic links, which are skipped rather than followed, and anything outside `.guardian/snapshots` and `.guardian/tmp`.
- Temp items younger than an hour, because a push or pull that is still running may be using them.

Do not run `clean` while a push is in progress. It would pull the archive out from under the upload (on Windows it simply reports the file as in use).

## Over time

Cleaning is manual. A cheap routine is `gdrn clean --keep 1 --yes` after a push, or `gdrn clean --dry-run` now and then to see how much space the archives use.

`gdrn clean` works in the current project (it must be a folder that has been through `gdrn init`, `gdrn pull` or `gdrn restore`). It does not look at other projects on the machine.
