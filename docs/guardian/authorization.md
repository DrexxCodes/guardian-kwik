# Authorization

| Action | owner | admin | developer | viewer |
|---|---|---|---|---|
| project.read | yes | yes | yes | yes |
| snapshot.read | yes | yes | yes | yes |
| snapshot.push | yes | yes | yes | no |
| snapshot.delete | yes | yes | no | no |
| project.delete | yes | no | no | no |

Server admins (users created with `admin create`) pass every check. Object and archive endpoints need push (write) or read rights on at least one project. Granting roles to other users is a planned CLI feature; the permission store and checks already exist.
