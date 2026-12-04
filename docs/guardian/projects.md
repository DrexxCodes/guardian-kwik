# Projects

A project has a stable id (`prj_...`), a name and a slug. The first `gdrn push` creates it and records the id in `.guardian/project.yaml`, so moving the directory does not create a new project. Creator becomes owner. Deleting removes metadata, not stored objects (until GC).
