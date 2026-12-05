# Projects

A project has a stable id (`prj_...`), a name and a slug. The first `gdrn push` creates it and records the id in `.guardian/project.yaml`, so moving the directory does not create a new project. Whoever creates the project is its creator (`ctor`); everyone else is a contributor (`ctbr`). See [authorization](authorization.md). Deleting removes metadata, contributions and bumped versions, not stored objects (until GC).
