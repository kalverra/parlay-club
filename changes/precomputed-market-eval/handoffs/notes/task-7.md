## Done

- Updated `.github/workflows/backup.yml` to check out the full repository and set up Go with `actions/setup-go@v7.1.0` and `go-version-file: go.mod`.
- Added a `Publish the market-wide eval report` step gated on `env.BACKUP_FILE != ''` that resolves `--print-version`, computes `--format snapshot` from the verified `$BACKUP_FILE`, uploads the timestamped JSON to `gs://$BUCKET/eval/market-eval-<version>/<YYYYMMDDTHHMMSSZ>.json`, and logs the object in `$GITHUB_STEP_SUMMARY`.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `backup.yml`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 8 still owns the `deploy.yml` missing-prefix seed and the `mise run eval-report` task.

## Commit

feat(ci): publish nightly market eval report

Production now reads the market-wide eval from GCS instead of replaying archives in the instance, so the nightly backup workflow must publish a fresh immutable snapshot for each deployed version.
