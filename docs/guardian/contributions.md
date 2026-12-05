# Contributions: how contributors and the creator work together

Only the creator of a project publishes versions. When anyone else pushes, nothing becomes a version. Their push waits as a **contribution** until the creator looks at it.

## As a contributor

```bash
gdrn pull my-project@1.0.0      # get the project (or any version)
# ...make your changes...
gdrn push -m "Fix the login bug"
```

```text
Project: my-project
Submitted for review as contribution #1.

The project creator can see it with `gdrn pending`. It becomes a version only if they approve it.
```

- The message (`-m` or `--message`, up to 2000 bytes) is what the creator reads. Add one.
- `--version 1.1.0` is optional and only a suggestion shown to the creator.
- Pushing identical content again does not make another contribution.
- `gdrn pending` lists your own contributions and their status. `gdrn pending dismiss <#>` withdraws one.
- Creator-only flags (`--alpha`, `--beta`, `--rc`, `--prime`, `--force`, `--approve`) give an error that says so.

## As the creator

```bash
gdrn status                         # "Pending Contributions: 1"
gdrn pending                        # who, when, how many files, and the message
gdrn pending show 1                 # one contribution in full
gdrn pending pull 1 --into ../review   # download it to look at it
```

To accept it, pull it into your project folder and push it back:

```bash
gdrn pending pull 1                 # puts bob's files into this folder (asks before overwriting yours)
gdrn diff                           # see exactly what changed against the latest version
gdrn push --version 1.1.0 --approve 1 -m "merged bob's fix"
```

`--approve 1` marks contribution #1 as approved by version 1.1.0. To decline instead:

```bash
gdrn pending dismiss 1
```

`gdrn pending --all` also shows approved and dismissed ones.

## Rules

- Contributions are numbered per project (`#1`, `#2`, ...). You can also use the long `sub_...` id.
- A contribution is never changed by anyone. Approving or dismissing only records the outcome; the content stays as it was sent.
- You can only approve a contribution that is still pending. Approving twice, or approving a dismissed one, fails.
- Contributors see only their own contributions. Other contributors' are "not found" to them.
- Pulling a contribution uses the normal restore safety: files you changed locally are never overwritten without asking (`--force` to skip the question).
- Deleting a project deletes its contributions and bumped versions with it.

## Over the API

```text
POST /v1/projects/{id}/submissions            submit (any signed-in user except the creator)
GET  /v1/projects/{id}/submissions[?all=1]    creator: everyone's; contributor: own
GET  /v1/submissions/{id}
POST /v1/submissions/{id}/dismiss
POST /v1/projects/{id}/snapshots              {"approves": "sub_..."} accepts a contribution
GET  /v1/projects/{id}/snapshots/sub_...      a contribution's content, readable like a version
```
