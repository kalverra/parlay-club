---
slug: eval-snapshot-backoff
run: 20261220-130255-eval-snapshot-backoff
outcome: done
generated: 2026-12-20T13:16:31Z
---

# Run summary: eval-snapshot-backoff

## Outcome

- Status: done
- Branch: eval-snapshot-backoff
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 12m1s
- Cost: $—
- Fresh input tokens: 651750
- Cache read tokens: 4407000
- Cache write tokens: 0
- Output tokens: 55998

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 3355403 | $— |
| gemini-4-neon-medium | 1759345 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 7m46s | 65% |
| Gate checks | 28s | 4% |
| Review | 2m1s | 17% |
| Other | 1m46s | 15% |

## Phases

### Phase 1: Split replay/save timeouts and add eval failure backoff

Tasks:

- [x] Add `WithReplayTimeout` (default 90s) and `WithSaveTimeout` (default 10s) to `eval.SnapshotCache` in `internal/eval/cache.go` so replay and `UpsertEvalSnapshot` use separate timeouts derived from the caller's shutdown-aware context, with unit tests in `internal/eval/cache_test.go` covering save-after-replay-near-deadline and parent-context shutdown cancellation.
- [x] Add `EvalSnapshotSource = "eval:snapshot"` and 5-minute failure backoff to `triggerEvalSnapshot` / `refreshEvalSnapshot` in `internal/refresh/refresh.go` (using `s.now()` at failure time, skipping backoff on shutdown, clearing on success and `ClearBackoff()`), update `internal/refresh/eval_snapshot_test.go` to cover cooldown, recovery, and shutdown behavior, and update `docs/concepts/data-refresh.md` (step 6 under `## One pass`) to reflect the 90s replay / 10s save timeouts and 5-minute failure backoff.

Phase totals: 2 checkpoints, 3m9s, $—, 1133622 input / 18188 output / 994170 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `WithReplayTimeout` (default 90s) and `WithSaveTimeout` (default 10s) to…

- Added `ReplayTimeout` (default `90s`), `SaveTimeout` (default `10s`), `WithReplayTimeout`, and `WithSaveTimeout` to `eval.SnapshotCache` in `internal/eval/cache.go` (ignoring non-positive values).
- Split `RefreshIfStale` into a replay context (`context.WithTimeout(ctx, c.replayTimeout())`, canceled after `loadSlate`) and a separate save context (`context.WithTimeout(ctx, c.saveTimeout())`) derived from the caller's shutdown-aware `ctx`, checking `ctx.Err()` before starting the upsert.
- Added an unexported `saveSnapshot` test hook on `SnapshotCache` (matching `loadSlate`) and unit tests in `internal/eval/cache_test.go` covering defaults/options, save survival after replay deadline expiry, and parent-context cancellation before and during save.

### Task 2: Add `EvalSnapshotSource = "eval:snapshot"` and 5-minute failure backoff to…

- Added `EvalSnapshotSource = "eval:snapshot"` and raised `evalSnapshotTimeout` to `90 * time.Second` in `internal/refresh/refresh.go`.
- Checked `s.paused(EvalSnapshotSource, now)` in `triggerEvalSnapshot` before acquiring `stopMu` or spawning a goroutine, passed a shutdown-aware context detached from request cancellation into `evalCache.RefreshIfStale` (keeping `evalSnapshotTimeout` on the `refreshEval` test hook), recorded `s.backOff(EvalSnapshotSource, s.now())` on non-shutdown errors, and cleared backoff on success.
- Added failure backoff, recovery, `ClearBackoff()`, and shutdown no-backoff tests/assertions in `internal/refresh/eval_snapshot_test.go`.
- Updated step 6 under `## One pass` in `docs/concepts/data-refresh.md` for the 90s replay / 10s save timeouts and 5-minute `eval:snapshot` failure backoff.

### Phase 2: Add Cloud Monitoring alerts for HTTP 429s and eval snapshot failures

Tasks:

- [x] Add `parlay_eval_snapshot_failures` log-based metric and the `"Parlay Club — HTTP 429s"` (`response_code="429"`, `>= 1` in 5m) and `"Parlay Club — Eval Snapshot Failures"` (`>= 2` in 15m) alert policies to `deploy/monitoring/apply.sh`, with manifest validation tests in `deploy/monitoring/monitoring_test.go`.

Phase totals: 2 checkpoints, 8m32s, $—, 3810796 input / 35621 output / 3329798 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `parlay_eval_snapshot_failures` log-based metric and the…

- Added the `parlay_eval_snapshot_failures` DELTA/INT64 log-based metric in `deploy/monitoring/apply.sh` matching `resource.type="cloud_run_revision"`, `resource.labels.service_name="${SERVICE}"`, and `jsonPayload.message="eval snapshot refresh failed"`.
- Added the `"Parlay Club — HTTP 429s"` alert policy (`run.googleapis.com/request_count` with `metric.label.response_code="429"`, `ALIGN_SUM`/`REDUCE_SUM` over `300s`, `COMPARISON_GT` `0`).
- Added the `"Parlay Club — Eval Snapshot Failures"` alert policy (`logging.googleapis.com/user/parlay_eval_snapshot_failures`, `ALIGN_SUM`/`REDUCE_SUM` over `900s`, `COMPARISON_GT` `1`).
- Updated the `apply.sh` usage comment to list the new metric and seven alert policies.
- Added `TestEvalSnapshotFailureMetricAndAlerts` in `deploy/monitoring/monitoring_test.go` using a generalized `readJSONHeredoc` helper to parse and validate the metric and both policy heredocs.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
