# Versions, channels and bumped versions

## Channels

A version number can have several builds. Push with a channel flag to say how finished one is. Only the creator can.

```bash
gdrn push --version 1.0.7 --alpha     # creates 1.0.7-alpha
gdrn push --version 1.0.7 --beta      # creates 1.0.7-beta
gdrn push --version 1.0.7 --rc        # creates 1.0.7-rc   (--RC works too)
gdrn push --version 1.0.7 --prime     # creates 1.0.7      (the stable release)
```

`--prime` is the stable version of the number and is also what you get with no channel flag, so `gdrn push --version 1.0.7` and `--prime` are the same. Use at most one channel flag. Without `--version` the timestamp version gets the suffix (`2026.12.01-1530-beta`). A suffix that is already there is not doubled (`--version 2.0.0-beta --beta` makes `2.0.0-beta`).

`gdrn snapshots list` shows the channel (`[beta]`) and message. `latest` still means the newest version of any channel.

## When the version already exists

Versions are immutable, so a taken name is never overwritten. `gdrn push` makes the next free one instead:

```text
A version like this already exists on the gdrn server, gdrn will make this version 1.0.7-a.
Hint: if you wanted to completely eviscerate the current version use the --force flag.
```

If `-a` is taken it uses `-b`, and so on (`-z`, then `-aa`, `-ab`, ...). Pushing exactly the same content under the same name does nothing ("Nothing changed"), so you never get an identical `-a`.

## `--force` and bumped versions

`--force` makes the new push take the name:

```bash
gdrn push --version 1.0.7 --force
```

The old version is not destroyed. It is moved to the **bumped** list, so a mistaken `--force` can be undone:

```bash
gdrn bumped                       # every version replaced by --force
gdrn bumped restore 1             # bring #1 back
gdrn bumped restore 1 --version 1.0.7-old
```

```text
Bumped versions of demo (replaced with --force)

    #  VERSION            BUMPED           BY         FILES
    1  1.0.7              2026-12-04 11:39 favour         3
```

- A bare `restore` brings the version back under its old name if that is free, otherwise under the first free `-a`, `-b`, `-c`... In practice the old name is taken by whatever replaced it, so you get `1.0.7-a` (or `-b` if `-a` exists).
- `--version V` restores it under exactly `V`. If `V` is taken the command fails and nothing changes.
- `bumped restore` accepts the list number (`1`, `b1`, `#1`) or the old version name (the most recent bump of that name).
- The restored version is the original snapshot, unchanged: same id, same hashes, same files. Only its name differs.
- `gdrn bumped --all` also lists ones that were already restored and what they came back as.
- `--force` on a name that does not exist just creates it. `--force` with identical content does nothing.
- Only the creator can use `--force`, `gdrn bumped` and `gdrn bumped restore`.

Not to be confused with `gdrn restore <version>`, which copies a version's files into your project folder. `gdrn bumped restore` changes which versions exist on the server.

## Over the API

```text
POST /v1/projects/{id}/snapshots   {"version","channel","message","force","approves",...}
GET  /v1/projects/{id}/bumped[?all=1]
POST /v1/projects/{id}/bumped/{ref}/restore   {"version": "optional"}
```

The push response carries `renamed_from` when a suffix was added and `bumped_ref` when `force` replaced a version.
