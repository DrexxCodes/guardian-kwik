# Authorization: creator and contributor

Every project has exactly two roles.

| | creator (`ctor`) | contributor (`ctbr`) |
|---|---|---|
| Who | whoever made the project (the first to push it) | everyone else with an account |
| See and pull the project and every version | yes | yes |
| Push a new version | yes | no: the push is **submitted for review** |
| Push on a channel (`--alpha`, `--beta`, `--rc`, `--prime`), `--force`, `--approve` | yes | no |
| See all contributions, pull, approve, dismiss them | yes | only their own (they can withdraw them) |
| `gdrn bumped` (list and restore replaced versions) | yes | no |
| Delete a snapshot or the project | yes | no |

You never grant roles. Nobody is invited or promoted: the creator is simply the account that created the project, and everyone else on the server is automatically a contributor on it. The same person can be the creator of one project and a contributor on another. `gdrn status` shows which you are, and `gdrn projects list` shows it per project.

## Server admins

Accounts made with `guardian-server admin create` are the operators of the server and act as creator on every project, so someone can always look after a project whose creator has left. Accounts for everyone else are made with:

```bash
guardian-server user create alice      # password from the prompt or GUARDIAN_USER_PASSWORD
```

On Windows the installer adds a **Create Guardian user (contributor)** shortcut to the Start menu.

## Visibility

Every signed-in user can see every project and read every version. A project is not private to its creator. If different groups must not see each other's code, run separate servers.

## Actions

| Action | creator | contributor |
|---|---|---|
| `project.read`, `snapshot.read` | yes | yes |
| `snapshot.submit` (upload and submit for review) | yes | yes |
| `snapshot.push` (publish a version) | yes | no |
| `submission.review` (all contributions, approve, dismiss) | yes | no |
| `bumped.manage` | yes | no |
| `snapshot.delete`, `project.delete` | yes | no |

Object and archive endpoints need only `snapshot.submit` or `snapshot.read`, which every signed-in user has: contributors must be able to upload what they submit. All checks go through one `Authorizer` (`internal/auth/authz.go`).

## From the older four-role model

Earlier builds had owner, admin, developer and viewer roles and no way to grant them. The creator of a project is still recorded as its owner, so existing projects keep their creator. Everyone else is now a contributor. The old `permissions.json` file is no longer read and can be deleted.
