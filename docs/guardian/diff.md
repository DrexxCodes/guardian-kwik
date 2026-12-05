# Diff

`gdrn diff` shows what changed in your working tree since a snapshot, and can zip the changed files.

```bash
gdrn diff [version] [--zip FILE] [--force]
```

| Flag | Meaning |
|---|---|
| `version` | Snapshot to compare with. Default: the latest snapshot of this project |
| `--zip FILE` | Write the added and modified files to `FILE`. A relative path is relative to where you run the command |
| `--force` | Overwrite `FILE` if it already exists. Without it `diff` refuses |
| `--json` | Machine-readable output (see below) |
| `--no-color` | Plain text even in a terminal (also set the `NO_COLOR` environment variable) |

## Output

```text
Comparing with my-project@1.0.0

  A  src/new.ts   4 B
  M  src/main.ts  4 B
  D  old.txt

1 added, 1 modified, 1 removed
```

- `A` added: the file exists now but is not in the snapshot.
- `M` modified: same path, different SHA-256. Timestamps are ignored, so saving a file without changing it is not a change, and neither is editing and then undoing.
- `D` removed: the file is in the snapshot but no longer on disk.

## Colors

In a terminal the list is color coded: **green** for `A`, **yellow** for `M` and **red** for `D`. The summary counts use the same colors (a zero is left plain), the `Zipped...` line is green, `No local changes` is green, and warnings and notes are yellow.

Colors never carry meaning alone: the letters and the words are always printed. They are off when:

- the output is a pipe or a file (`gdrn diff | less`, CI logs),
- `--json` is used,
- `--no-color` is passed,
- the `NO_COLOR` environment variable is set to anything (see [no-color.org](https://no-color.org)), or `TERM=dumb`.

On Windows, `gdrn` switches on ANSI processing for the console itself, so colors work in Windows Terminal, PowerShell and recent `cmd.exe` windows. If a console refuses, `gdrn` prints plain text.

`gdrn status` shows the same count as `Local Changes` and points you here when it is not zero.

## How it works

1. Fetch the manifest of the chosen snapshot from the server.
2. Scan the project with the same `.guardianignore` rules and secret guard as `gdrn snapshot` and `gdrn push`, hashing every file.
3. Compare paths and hashes. Nothing is uploaded and nothing in the project is changed.

Because the manifest comes from the server, you must be connected and signed in. If the project was never pushed, or the version does not exist, the error says so (`gdrn push`, `gdrn snapshots list`).

## The zip

- It contains only the `A` and `M` files, stored at their paths relative to the project root, so unzipping it over another copy of the project applies your changes.
- Removed files cannot be put in a zip. They are listed in the output and left out.
- If nothing was added or modified, no zip is written.
- The zip is written to a temporary file and moved into place, so a failure never leaves a half-written zip. Every file is re-hashed while it is archived. If you edit a file while the zip is being made, `diff` stops with `integrity_mismatch` instead of producing a zip that does not match the list.
- Zips are deterministic (sorted, fixed timestamps), like snapshot archives.
- Put the zip outside the project. A zip inside the project is a new file on the next scan, so `diff` warns you. Zips under `.guardian/` or matched by `.guardianignore` are fine. A previous zip at the same path is never zipped into itself.

## Secrets

Files the secret guard withholds (`.pem`, `.key`, SSH keys, `.env.*` and similar) are never compared or zipped, and `diff` prints a note naming them. There is no `--include-secrets` on `diff` on purpose: a zip is made to be copied around.

## JSON

```json
{
  "project": "my-project",
  "against": "1.0.0",
  "added":    [{"path": "src/new.ts",  "size": 4}],
  "modified": [{"path": "src/main.ts", "size": 4}],
  "removed":  [{"path": "old.txt",     "size": 4}],
  "withheld": ["certs/key.pem"],
  "zip": {"path": "/abs/changes.zip", "files": 2, "size": 304}
}
```

The three lists are always present (empty means `[]`). `withheld`, `zip` and `zip.inside_project` appear only when relevant. For removed files `size` is the size in the snapshot. Exit code is `0` when the command ran, whether or not there are changes. Count the lists to decide in a script.
