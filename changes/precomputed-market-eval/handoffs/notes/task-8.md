## Done

- Updated `.github/workflows/deploy.yml` to preserve the verified replica at `$RUNNER_TEMP/replica.db`, set up Go, check `gs://$BUCKET/eval/market-eval-<version>/`, and only compute and upload the initial timestamped report when the prefix is empty and the replica exists, before the image build and drain.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `deploy.yml`.
- Added `scripts/eval-report.sh` and the `mise run eval-report` task to reuse or download the newest verified prod backup and write `data/market-eval.json` via `cmd/eval --format snapshot`.
- Documented the deploy report seed and the local `mise run eval-report` task in `docs/runbooks/deploy.md` and `docs/guides/local-dev.md`.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

feat(ci): seed market eval report on deploy

A deploy that introduces a new eval snapshot version must publish an initial report before the new revision serves traffic, otherwise `/docs/market-eval` would stay unavailable until the next nightly backup. The new local task builds the same snapshot from the newest verified production backup for development and clone runs.
