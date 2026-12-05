# Contributing

Developed by Drexx Technologies. Read [docs/development/architecture-rules.md](docs/development/architecture-rules.md) first, then [docs/development/contributing.md](docs/development/contributing.md).

Short version: small packages, interfaces where replacement is expected, constructor injection, typed errors, tests and docs with every feature, no giant files, no hidden global state.

## Releases

Push a tag like `v1.0.7` and GitHub Actions builds and publishes everything (all platforms, the Windows installer, a Docker image). Add a `## [1.0.7]` section to `CHANGELOG.md` first: it becomes the release notes. See [docs/deployment/releases.md](docs/deployment/releases.md).
