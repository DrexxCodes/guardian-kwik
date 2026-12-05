# Releases

Pushing a version tag builds and publishes everything. You do not run anything by hand.

```bash
# 1. add a "## [1.0.7] - 2026-12-04" section to CHANGELOG.md and commit
# 2. tag and push
git tag v1.0.7
git push origin v1.0.7
```

The workflow is `.github/workflows/release.yml`. It does this, in order:

1. **Version.** Reads the tag (`v1.0.7` gives `1.0.7`) and refuses anything that is not `vMAJOR.MINOR.PATCH` with an optional suffix (`v1.0.7-beta.1`, `v1.0.7-rc.1`). A tag with a suffix is published as a **pre-release**.
2. **Test.** `go vet` and `go test` for Guardian and Kwik on Linux (with the race detector), macOS and Windows. Linux blocks a release. macOS and Windows are reported but do not block yet: remove the `continue-on-error` line once they have been green.
3. **Build.** `gdrn`, `guardian-server` and `kwik` for Linux, macOS and Windows, each on amd64 and arm64, with the version stamped in (`gdrn --version` prints the tag's version). Linux and macOS come as `.tar.gz`, Windows as `.zip`.
4. **Installer.** The Windows installer, `GuardianKwik-Setup-<version>.exe`, built with Inno Setup on a Windows runner.
5. **Release.** A GitHub Release for the tag with all the files, a `SHA256SUMS` file, and notes taken from the matching section of `CHANGELOG.md` (falling back to `[Unreleased]`, then to a one-line note).
6. **Docker.** A multi-arch (amd64 and arm64) image of the server at `ghcr.io/<owner>/<repo>/guardian:<version>`. Pre-releases do not move the `latest` tag.

## Files

| File | Platform |
|---|---|
| `guardian-kwik_<version>_linux_amd64.tar.gz`, `..._linux_arm64.tar.gz` | Linux |
| `guardian-kwik_<version>_darwin_amd64.tar.gz`, `..._darwin_arm64.tar.gz` | macOS (Intel, Apple silicon) |
| `guardian-kwik_<version>_windows_amd64.zip`, `..._windows_arm64.zip` | Windows |
| `GuardianKwik-Setup-<version>.exe` | Windows installer (both architectures) |
| `SHA256SUMS` | checksums of all of the above |

Each archive holds `gdrn`, `guardian-server`, `kwik`, `README.md` and `CHANGELOG.md`. Check a download with `sha256sum -c SHA256SUMS --ignore-missing`.

## Trying it without publishing

In GitHub, open **Actions, Release, Run workflow** and type a version such as `0.0.0-test`. It builds and tests everything and keeps the files as workflow artifacts for a few days. It creates no release, no tag and no image.

To build one target on your own machine:

```bash
bash .github/scripts/package.sh 0.0.0-test linux amd64 dist     # any of linux, darwin, windows x amd64, arm64
```

## If something fails

- **A bad tag name.** Delete it (`git push --delete origin v1.0.7`, `git tag -d v1.0.7`) and tag again.
- **A failed run.** Fix the cause, then re-run the failed jobs from the Actions page. If the release already exists, the files are re-uploaded to it.
- **macOS or Windows tests red.** They do not block the release. Look at them before you announce it.
- **Installer job red.** The installer is the one part that only runs on Windows, so this is where a problem in `GuardianKwik.iss` shows up first. Run `installer\build.ps1 -Version 0.0.0-test` on a Windows machine to reproduce it.
- **Docker job red.** The binaries and the release are unaffected. It needs the repository's *Packages* permission, which is on by default for the workflow token.

## One-time setup

- Settings, Actions, General, *Workflow permissions*: *Read and write* (the release job asks for `contents: write` itself, but the organization must not forbid it).
- Optionally make the container package public (Packages, guardian, Package settings) so servers can pull it without logging in.
