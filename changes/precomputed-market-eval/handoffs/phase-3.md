# Phase 3: Phase 3: Drop SQLite eval cache tables and clean up dead storage and monitoring

## Done

### Task 5: Add `internal/db/migrations/0050_drop_eval_cache_tables.sql` dropping `eval_game_cache`…

- Added `internal/db/migrations/0050_drop_eval_cache_tables.sql` to drop `eval_game_cache` and `eval_snapshots`, updated `internal/db/migrate_test.go` to schema version 50 with fresh and upgrade-path coverage, and updated `internal/db/migrate_internal_test.go` expectations.
- Deleted the dead SQLite eval cache files (`internal/db/eval_game_cache*.go`, `internal/db/eval_snapshots*.go`), the per-game cache loader and tests (`internal/eval/game_cache*.go`), and the SQLite-backed `SnapshotCache` in `internal/eval/cache*.go`, leaving only `Snapshot` and `SnapshotVersion`.
- Removed `eval_game_cache` and `eval_snapshots` from sandbox reset, prod clone rewind, and the reset test, and updated `docs/reference/schema.md` plus stale eval-cache references in `docs/reference/sandbox-replay.md`, `docs/concepts/archive.md`, and `internal/db/archive.go`.

### Task 6: Remove the dead production eval-snapshot-failure metric, policy, dashboard panel, and…

- Removed the dead `parlay_eval_snapshot_failures` metric and `Parlay Club — Eval Snapshot Failures` policy definitions, the `Eval Snapshot Failures` dashboard tile, and the test assertions that covered them.
- Added both retired names to `deploy/monitoring/retired.json` so `apply.sh` deletes the live GCP metric and policy, with `monitoring_test.go` and `definitions_test.go` tracking the retired entries and reduced policy count (11 → 10).
- Kept the Cloud Run HTTP 429 alert and its tests intact.
- No additional code changes were needed this turn: the cleanup was already landed in the working tree by the Phase 2 review fix pass, and `go test ./deploy/monitoring/...` passes.

### Phase review fix

- Moved `openCacheTestStore`, `seedEvalFixture`, `archiveGameResp`, and `TestEvaluateSlateWithContextCancellation` from `internal/eval/cache_test.go` into `internal/eval/loader_internal_test.go`, then deleted the now-misnamed `cache_test.go`.
- Dropped the unused `time.Time` return from `seedEvalFixture` and removed its trailing `return kickoff`.

## Deviations

### Task 5

- Moved `gameCoverage` and `DataCoverage.addGame` from deleted `internal/eval/game_cache.go` into `internal/eval/types.go` because `LoadMarketSlate` still uses them.
- Kept the shared eval fixture and `TestEvaluateSlateWithContextCancellation` in `internal/eval/cache_test.go` while dropping the `SnapshotCache` tests; `gameCoverage` no longer carries unused JSON tags.
- Cleaned stale eval-cache mentions outside `schema.md` (`sandbox-replay.md`, `archive.md`, `archive.go`) to avoid documenting deleted tables and functions.

## Open issues

### Task 5

- None.

## Next-phase notes

### Task 5

- Phase 4 still owns the `backup.yml` and `deploy.yml` snapshot publishing/upload steps and the `mise run eval-report` task.
- Monitoring cleanup was already completed in the Phase 2 fix pass; the HTTP 429 alert remains intact.
- `Snapshot` no longer has a `Watermark` field; `ReportCache` and `ComputeInMemory` use only `Report`, `Version`, and `ComputedAt`.

### Task 6

- Phase 4 still owns publishing versioned reports from `backup.yml` and `deploy.yml` and adding the `mise run eval-report` task.
- Running `deploy/monitoring/apply.sh` against GCP will remove the live retired metric and policy; the dashboard and remaining ten alerts apply unchanged.

### Phase review fix

`internal/eval/loader_internal_test.go` now owns the shared loader fixture and cancellation test alongside the loader tests.

## Files touched

- `docs/concepts/archive.md`
- `docs/reference/sandbox-replay.md`
- `docs/reference/schema.md`
- `internal/db/archive.go`
- `internal/db/eval_game_cache.go`
- `internal/db/eval_game_cache_test.go`
- `internal/db/eval_snapshots.go`
- `internal/db/eval_snapshots_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0050_drop_eval_cache_tables.sql`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/eval/game_cache.go`
- `internal/eval/game_cache_test.go`
- `internal/eval/loader.go`
- `internal/eval/loader_internal_test.go`
- `internal/eval/types.go`
- `internal/prodclone/rewind.go`
- `internal/sandbox/reset.go`
- `internal/sandbox/reset_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint changed: internal/eval/loader_internal_test.go, test 6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
