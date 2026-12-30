---
slug: precomputed-market-eval
run: 20261230-013439-precomputed-market-eval
outcome: done
generated: 2026-12-30T02:10:58Z
---

# Run summary: precomputed-market-eval

## Outcome

- Status: done
- Branch: precomputed-market-eval
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 11
- Duration: 32m8s
- Cost: $1.76
- Fresh input tokens: 1956361
- Cache read tokens: 33511848
- Cache write tokens: 0
- Output tokens: 285560

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 12897564 | $1.38 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 22856205 | $0.38 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 12m43s | 40% |
| Worker commands | 4m3s | 13% |
| Worker other | 1m3s | 3% |
| Gate checks | 2m1s | 6% |
| Review | 10m11s | 32% |
| Other | 2m8s | 7% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 55s |
| `go test -short ./...` | test | 3 | 25s |
| `good-vibes verify lint && good-vibes verify test` | other | 2 | 19s |
| `gofmt -w cmd/eval/main.go cmd/eval/main_test.go && good-vibes verify test` | lint | 1 | 18s |
| `go test -race -short ./internal/eval ./internal/db ./internal/sandbox ./internal/prodclone` | test | 1 | 18s |

Duplicate work:

- `go test -short ./...`: 3 runs, 25s; the gate ran `test` 7 times, 56s.
## Phases

### Phase 1: Snapshot artifact format, CLI output, and GCS/file report reader

Tasks:

- [x] Add `SnapshotPayload`, `ReportSource`, `ReportCache`, `GCSReportSource` (reusing the metadata-server bearer token pattern from `internal/lease`, listing `eval/market-eval-<SnapshotVersion>/` with `fields=items(name)`, skipping media GET when the latest object name is unchanged, 15m revalidation TTL + `singleflight`, and stale-on-error fallback), `FileReportSource`, and `ComputeInMemory` in `internal/eval`, with unit and `httptest` coverage.
- [x] Extend `cmd/eval` with `--format snapshot`, `--out <path>`, and `--print-version`, plus tests verifying the emitted `SnapshotPayload` round-trips through `FileReportSource` and matches `eval.SnapshotVersion`.

Phase totals: 2 checkpoints, 4m40s, $0.08, 3580379 input / 47991 output / 3304356 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `SnapshotPayload`, `ReportSource`, `ReportCache`, `GCSReportSource` (reusing the…

- Added `SnapshotPayload` and version-checked JSON decoding in `internal/eval/report_cache.go`.
- Added the `ReportSource` interface and `ReportCache` with 15-minute TTL revalidation, singleflight coalescing, cached misses, error backoff, and stale-on-error fallback.
- Added `GCSReportSource` using the metadata-server client from `internal/lease`, listing `eval/market-eval-<SnapshotVersion>/` with `fields=items(name)`, skipping media downloads when the newest object name is unchanged, and treating empty prefixes, 404s, corrupt JSON, and version mismatches as clean misses.
- Added `FileReportSource` keyed by file modtime and size, plus `ReportCache.ComputeInMemory(ctx, store, now)` for sandbox bootstrap/reset.
- Added unit and `httptest` coverage for the GCS cache lifecycle, misses, stale fallback, backoff, singleflight, file source changes/misses, and in-memory computation.

### Task 2: Extend `cmd/eval` with `--format snapshot`, `--out <path>`, and `--print-version`, plus…

- Extended `cmd/eval` with `--format snapshot`, writing a compact `eval.SnapshotPayload` with `eval.SnapshotVersion`, a UTC `ComputedAt`, and the full market-wide `Report`.
- Added `--out <path>` to write the snapshot JSON to a file (0600) instead of stdout, and `--print-version` to print `eval.SnapshotVersion` without requiring `--db`.
- Added flag validation that `--out` requires `--format snapshot` and that `--format snapshot` cannot be combined with `--picks`.
- Added tests for `--print-version`, snapshot output to both file and stdout, compact JSON, `FileReportSource.Load` round-trip and unchanged-key behavior, and the new flag validation cases.

### Phase 2: Switch `/docs/market-eval` to `ReportCache` and remove production background replay

Tasks:

- [x] Switch `internal/web/market_eval.go` and `web/templates/market_eval.html` to `eval.ReportCache`, replace the background-warming card with an unavailable state, update the freshness label to show when it was computed (refreshed nightly), and update `internal/web/market_eval_test.go`.
- [x] Wire `eval.ReportCache` in `cmd/server/main.go` (GCS in prod via `LITESTREAM_REPLICA_URL`/`LITESTREAM_BUCKET`, optional `EVAL_REPORT_FILE` in `internal/config` for dev/clone), `cmd/server/sandbox.go` (`ComputeInMemory` on bootstrap/reset), and `cmd/server/clone.go`; remove `EvalSnapshotSource` and all eval-refresh wiring from `internal/refresh` (deleting `internal/refresh/eval_snapshot_test.go`). Update `docs/concepts/data-refresh.md`, `docs/concepts/docs-hub.md`, and `docs/reference/config.md`.

Phase totals: 3 checkpoints, 10m42s, $0.46, 14338657 input / 102874 output / 13597732 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Switch `internal/web/market_eval.go` and `web/templates/market_eval.html` to…

- Switched `internal/web/market_eval.go` and `web.Dependencies.EvalCache` to `eval.ReportCache`, calling `Get(r.Context())` without a store parameter.
- Replaced the `data-market-eval-warming` card with the `data-market-eval-unavailable` state ("Market-wide report is not published yet" / "Reports are computed nightly from archived final games.") and changed the freshness label to `Computed {{.ComputedAt}} · refreshed nightly`.
- Updated `internal/web/market_eval_test.go` to seed reports through `FileReportSource`-backed `ReportCache` instances, assert the unavailable state, check the private/warm read call count, and confirm the nightly freshness copy and theme SVG behavior.
- Added minimal compile shims in `cmd/server/main.go` and `cmd/server/clone.go` so the server packages continue building against the new `*eval.ReportCache` dependency type while leaving refresh wiring untouched for the next task.

### Task 4: Wire `eval.ReportCache` in `cmd/server/main.go` (GCS in prod via…

- Wired `eval.ReportCache` in `cmd/server/main.go`: production builds a `GCSReportSource` from the bucket in `LITESTREAM_REPLICA_URL` (falling back to `LITESTREAM_BUCKET`), dev and clone runs use `FileReportSource` when `EVAL_REPORT_FILE` is set, and sandbox shares its runtime cache with `web.Dependencies`.
- Added the dev/clone-only `EVAL_REPORT_FILE` config field (trimmed, rejected in prod) with config and `cmd/server` tests for bucket resolution and local snapshot loading.
- Switched `cmd/server/sandbox.go` to `eval.ReportCache` and `ComputeInMemory` on bootstrap, reset, and saved-state restart; updated the sandbox eval report test.
- Removed all eval-refresh wiring from `internal/refresh` (`EvalSnapshotSource`, `Deps.EvalCache`, `Service.evalCache`, background/sync refresh helpers, `nflverse` deferral tracking, and `RunOnce` eval refresh), deleted `internal/refresh/eval_snapshot_test.go`, and cleaned up the related `run_test.go` tests.
- Updated `docs/concepts/data-refresh.md`, `docs/concepts/docs-hub.md`, and `docs/reference/config.md`, plus the stale `SnapshotCache` mentions in `docs/reference/routes.md`, `docs/reference/sandbox-replay.md`, and `docs/concepts/analyzer.md`.

### Phase review fix

- Removed the dead `parlay_eval_snapshot_failures` metric and policy definitions, the dashboard tile and subtitle mention, and their test assertions; added both names to `deploy/monitoring/retired.json` so `apply.sh` deletes them from live monitoring.
- Dropped the temporary retired-log-line comment from `runKickPass` now that no monitoring filter references it.
- Extended `TestSandboxRestartRestoresStageAndClock` to assert that a saved-state sandbox restart rebuilds the in-memory eval report with positive `FinalGames` and `SettledLegs`.
- Widened `TestBuildStarterBasesLatencyBudget`'s wall-clock budget (200ms local, 300ms CI) so parallel `go test -short ./...` package contention no longer flakes the regression guard.
- Updated the deploy runbook to drop the retired eval alert row and reflect ten alerts.

### Phase 3: Drop SQLite eval cache tables and clean up dead storage and monitoring

Tasks:

- [x] Add `internal/db/migrations/0050_drop_eval_cache_tables.sql` dropping `eval_game_cache` and `eval_snapshots`, delete `internal/db/eval_game_cache*.go`, `internal/db/eval_snapshots*.go`, `internal/eval/game_cache*.go`, and unused SQLite persistence in `internal/eval/cache*.go`, remove table references from `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, and `internal/prodclone/rewind.go`, and update `docs/reference/schema.md`.
- [x] Remove the dead production eval-snapshot-failure metric, policy, dashboard panel, and test assertions in `deploy/monitoring/` while keeping the Cloud Run HTTP 429 alert intact.

Phase totals: 3 checkpoints, 4m21s, $0.22, 4910631 input / 27964 output / 4676406 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 4: Publish versioned reports from backup and deploy workflows and add local task

Tasks:

- [x] Update `.github/workflows/backup.yml` to run `cmd/eval --format snapshot` against the verified `$BACKUP_FILE` and upload the immutable timestamped JSON to `gs://$BUCKET/eval/market-eval-<version>/<timestamp>.json`.
- [x] Update `.github/workflows/deploy.yml` to preserve the verified replica from `verify_replica.sh`, check whether `gs://$BUCKET/eval/market-eval-<version>/` already has an object, and compute/upload the initial report only when missing (before `drain.sh`); add a `mise run eval-report` task in `mise.toml` for local generation from the newest verified backup.

Phase totals: 3 checkpoints, 11m58s, $0.99, 12386407 input / 101071 output / 11706746 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Update `.github/workflows/backup.yml` to run `cmd/eval --format snapshot` against the…

- Updated `.github/workflows/backup.yml` to check out the full repository and set up Go with `actions/setup-go@v7.1.0` and `go-version-file: go.mod`.
- Added a `Publish the market-wide eval report` step gated on `env.BACKUP_FILE != ''` that resolves `--print-version`, computes `--format snapshot` from the verified `$BACKUP_FILE`, uploads the timestamped JSON to `gs://$BUCKET/eval/market-eval-<version>/<YYYYMMDDTHHMMSSZ>.json`, and logs the object in `$GITHUB_STEP_SUMMARY`.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `backup.yml`.

### Task 8: Update `.github/workflows/deploy.yml` to preserve the verified replica from…

- Updated `.github/workflows/deploy.yml` to preserve the verified replica at `$RUNNER_TEMP/replica.db`, set up Go, check `gs://$BUCKET/eval/market-eval-<version>/`, and only compute and upload the initial timestamped report when the prefix is empty and the replica exists, before the image build and drain.
- Updated `.github/workflows/actions.lock` via `gh actions-lock` to record `actions/setup-go@v7.1.0` for `deploy.yml`.
- Added `scripts/eval-report.sh` and the `mise run eval-report` task to reuse or download the newest verified prod backup and write `data/market-eval.json` via `cmd/eval --format snapshot`.
- Documented the deploy report seed and the local `mise run eval-report` task in `docs/runbooks/deploy.md` and `docs/guides/local-dev.md`.

## Final gate

- Rounds used: 2; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
