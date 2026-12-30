# Phase 4: Phase 4: Publish versioned reports from backup and deploy workflows and add local task

## Done

### Task 7: Update `.github/workflows/backup.yml` to run `cmd/eval --format snapshot` against the…

- Updated `.github/workflows/backup.yml` to check out the full repository and set up Go with `actions/setup-go@v7.1.0` and `go-version-file: go.mod`.
- Added a `Publish the market-wide eval report` step gated on `env.BACKUP_FILE != ''` that resolves `--print-version`, computes `--format snapshot` from the verified `$BACKUP_FILE`, uploads the timestamped JSON to `gs://$BUCKET/eval/market-eval-<version>/<YYYYMMDDTHHMMSSZ>.json`, and logs the object in `$GITHUB_STEP_SUMMARY`.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `backup.yml`.

### Task 8: Update `.github/workflows/deploy.yml` to preserve the verified replica from…

- Updated `.github/workflows/deploy.yml` to preserve the verified replica at `$RUNNER_TEMP/replica.db`, set up Go, check `gs://$BUCKET/eval/market-eval-<version>/`, and only compute and upload the initial timestamped report when the prefix is empty and the replica exists, before the image build and drain.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `deploy.yml`.
- Added `scripts/eval-report.sh` and the `mise run eval-report` task to reuse or download the newest verified prod backup and write `data/market-eval.json` via `cmd/eval --format snapshot`.
- Documented the deploy report seed and the local `mise run eval-report` task in `docs/runbooks/deploy.md` and `docs/guides/local-dev.md`.

## Deviations

None.

## Open issues

### Task 8

- None.

## Next-phase notes

### Task 7

- Task 8 still owns the `deploy.yml` missing-prefix seed and the `mise run eval-report` task.

### Task 8

- None.

## Files touched

- `.github/workflows/actions.lock`
- `.github/workflows/backup.yml`
- `.github/workflows/deploy.yml`
- `docs/guides/local-dev.md`
- `docs/runbooks/deploy.md`
- `mise.toml`
- `scripts/eval-report.sh`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: gv-fix changed: docs/guides/local-dev.md, betterleaks 100ms, actionlint 0s, shellcheck 300ms; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
