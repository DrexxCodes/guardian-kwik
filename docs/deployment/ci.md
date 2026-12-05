# CI

Set `GUARDIAN_SERVER` and `GUARDIAN_TOKEN` as secrets, then `gdrn pull name@version --force --quiet` or `gdrn push --version $CI_COMMIT_SHA --json`. `gdrn diff --json` prints the added, modified and removed files since the latest snapshot, and `gdrn diff --zip changes.zip` archives the added and modified ones (it needs `GUARDIAN_SERVER` and `GUARDIAN_TOKEN` too). Deployment platforms never need Guardian: a project stays a normal project.

## Kwik in CI

```bash
kwik install --ci
```

`--ci` installs strictly from `kwik.lock` (or `package-lock.json`), never resolves new versions, and never writes the lock. If `package.json` drifted from the lock it fails with `lock_out_of_date`. Cache `~/.kwik/store` between runs to skip downloads. Lifecycle scripts are not run.
