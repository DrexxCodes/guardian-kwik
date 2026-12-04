# 0007 node_modules is real directories, hard-linked from the store

Status: accepted

## Context
Kwik wants one copy of each package on disk shared by many projects, and a project that stays normal. pnpm shares packages by making `node_modules/<name>` a symlink into a store. Node resolves symlinks to their real path, so a package inside the store looks for its own dependencies next to its real location, and pnpm needs a second layer of symlinks to make that work. Some tools (bundlers, watchers, Docker COPY, deploy platforms, editors) handle that structure badly.

## Decision
Materialize `node_modules` as the same tree npm would create: real directories, with every file hard-linked from the immutable store (copied if hard links fail, for example across filesystems). Only `.bin` entries are symlinks, as in npm.

## Consequences
- Node, TypeScript, bundlers, Jest, Docker and hosting platforms see an ordinary npm layout. Transitive resolution works with no special handling.
- Disk use is shared: the same inode backs the file in every project.
- Store files are read-only, so in-place edits of files under `node_modules` fail instead of corrupting other projects.
- Deleting `node_modules` or a store package never breaks the other side, because inodes live while any link exists.
- A cross-device store falls back to copying, which loses sharing but stays correct.
- Duplicated versions are nested exactly like npm, so `node_modules` can contain more than one copy of a package when ranges conflict.
