# Design: Stop eval snapshot retry loops from saturating Cloud Run

## Key decisions

- **Approach:** Split replay and persistence timeouts inside `eval.SnapshotCache` (both derived from the caller's
  shutdown-aware context, defaulting to a 90-second replay deadline and a 10-second save deadline) rather than using
  `context.WithoutCancel` on the upsert, so a completed replay never discards its work on save while shutdown still
  cancels writes promptly. Reuse `refresh.Service`'s existing 5-minute in-memory backoff map (`paused`, `backOff`,
  `clearBackoff`) under `EvalSnapshotSource = "eval:snapshot"` for background `Kick()` triggers. Add two Cloud
  Monitoring alerts in `deploy/monitoring/apply.sh`: Cloud Run HTTP 429 (`response_code="429"` >= 1 in 5m) and a
  dedicated log-based metric `parlay_eval_snapshot_failures` (`eval snapshot refresh failed` >= 2 in 15m).
- **Touches:** `internal/eval/cache.go` (and tests), `internal/refresh/refresh.go` (and tests),
  `deploy/monitoring/apply.sh` (and `deploy/monitoring/monitoring_test.go`), and `docs/concepts/data-refresh.md`. No
  changes to SQLite schema, `SnapshotVersion`, eval grading semantics, or `/docs/market-eval` UI.
- **Done when:** A failed background eval refresh skips `Kick()` retries for 5 minutes from failure time (clearing on
  success or `ClearBackoff()`, and never backing off on shutdown cancellation); a replay that finishes just before its
  90-second deadline still persists under a fresh 10-second shutdown-aware save timeout; and
  `deploy/monitoring/apply.sh` provisions HTTP 429 and repeated eval snapshot failure alerts verified by
  `go test ./deploy/monitoring/...` and `shellcheck`.

## Context

### Before

```mermaid
sequenceDiagram
  participant Visit as Full-page GET (Kick)
  participant Refresh as refresh.Service
  participant Cache as eval.SnapshotCache
  participant DB as SQLite

  Visit->>Refresh: triggerEvalSnapshot(now)
  Note over Refresh: No backoff check
  Refresh->>Cache: RefreshIfStale(evalCtx [45s + stopCtx])
  Cache->>DB: EvalWatermark + LoadMarketSlate (36-45s)
  Cache->>Cache: EvaluateSlate
  Cache->>DB: UpsertEvalSnapshot(evalCtx)
  Note over Cache,DB: Shares same 45s deadline -> context deadline exceeded
  DB-->>Refresh: error (watermark still stale)
  Note over Refresh: Logs warn, no backoff recorded
  Visit->>Refresh: Next GET retries immediately
```

Key invariants in the existing code:

- `refresh.Service` already owns an in-memory backoff map (`s.backoff`, 5-minute `failureBackoff`) with `paused`,
  `backOff`, `clearBackoff`, and `ClearBackoff()` (called on sandbox reset). `GameDayPrefillSource` already uses this
  exact pattern.
- `refresh.Service.Shutdown(ctx)` cancels `s.stopCtx` and drains `s.wg` inside an 8-second budget before SQLite closes.
  Any background DB write must cancel on `s.stopCtx`.
- `eval.SnapshotCache.RefreshIfStale(ctx, store, now)` is called from `refresh.Service` (`Kick` via
  `triggerEvalSnapshot`, and `RunOnce` synchronously) and from `cmd/server/sandbox.go`.
- `internal/web` never emits HTTP 429; every `429` on Cloud Run is an instance queue-timeout abort.
- `deploy/monitoring/apply.sh` manages log-based metrics and alert policies idempotently, tested by
  `deploy/monitoring/monitoring_test.go`.

## Approach

### After

```mermaid
sequenceDiagram
  participant Visit as Full-page GET (Kick)
  participant Refresh as refresh.Service
  participant Cache as eval.SnapshotCache
  participant DB as SQLite

  Visit->>Refresh: triggerEvalSnapshot(now)
  alt s.paused("eval:snapshot", now)
    Refresh-->>Visit: skip (in 5m cooldown)
  else not paused
    Refresh->>Cache: RefreshIfStale(stopAwareCtx)
    Note over Cache: replayCtx = WithTimeout(ctx, 90s)
    Cache->>DB: EvalWatermark + LoadMarketSlate(replayCtx)
    Cache->>Cache: EvaluateSlate
    Note over Cache: saveCtx = WithTimeout(ctx, 10s)
    Cache->>DB: UpsertEvalSnapshot(saveCtx)
    alt success
      Refresh->>Refresh: s.clearBackoff("eval:snapshot")
    else failure (not stopping)
      Refresh->>Refresh: s.backOff("eval:snapshot", s.now())
    end
  end
```

### 1. Split replay and save timeouts in `eval.SnapshotCache`

Add optional timeouts on `eval.SnapshotCache`:

- `ReplayTimeout time.Duration` (via `WithReplayTimeout(d)`, default `defaultReplayTimeout = 90 * time.Second`)
- `SaveTimeout time.Duration` (via `WithSaveTimeout(d)`, default `defaultSaveTimeout = 10 * time.Second`)

Inside `RefreshIfStale(ctx, store, now)`:

- Treat `ctx` as the parent/shutdown context.
- Derive `replayCtx, replayCancel := context.WithTimeout(ctx, c.replayTimeout())` for `EvalWatermark` and `loadSlate`.
  Call `replayCancel()` once `loadSlate` returns.
- After `EvaluateSlate(slate)` and `json.Marshal(report)`, check `ctx.Err()` (shutdown/caller cancel), then derive
  `saveCtx, saveCancel := context.WithTimeout(ctx, c.saveTimeout())` for `store.UpsertEvalSnapshot(saveCtx, ...)`.
- Because `saveCtx` derives from `ctx` (not `replayCtx`), finishing replay at 89.9 seconds gives `UpsertEvalSnapshot` a
  full 10 seconds to commit, while `s.stopCtx` cancellation still aborts the write immediately on shutdown.
- Keep `RefreshIfStale`'s signature unchanged so `cmd/server/sandbox.go` and existing tests keep working without churn.

### 2. Failure cooldown in `refresh.Service`

- Define `EvalSnapshotSource = "eval:snapshot"` alongside the other source constants in `internal/refresh/refresh.go`.
- Update `evalSnapshotTimeout` to `90 * time.Second` (used for the `refreshEval` test hook or passed via
  `WithReplayTimeout` when needed) and pass a shutdown-aware `baseCtx` (canceled on `s.stopCtx`, detached from request
  cancellation via `context.WithoutCancel(ctx)`) into `RefreshIfStale` so `SnapshotCache` manages the split replay/save
  deadlines cleanly.
- In `triggerEvalSnapshot(now)`: check `s.paused(EvalSnapshotSource, now)` before acquiring `s.evalRunning` or spawning
  a goroutine, so paused `Kick()` calls return immediately with zero goroutine or DB work.
- In `refreshEvalSnapshot(ctx, now)`:
  - On success: call `s.clearBackoff(EvalSnapshotSource)`.
  - On error when `!s.stopping()`: log `"eval snapshot refresh failed"` and call
    `s.backOff(EvalSnapshotSource, s.now())` using the current clock time at failure (not the earlier kick start time)
    so a slow failure still gets a full 5-minute cooldown.
  - On error when `s.stopping()`: do not log a failure and do not record backoff (matching every other refresh source).
- `RunOnce` continues calling `refreshEvalSnapshot` directly (bypassing `triggerEvalSnapshot`'s `paused` guard) and
  clears backoff on success. `ClearBackoff()` automatically clears `EvalSnapshotSource` on sandbox reset.

### 3. Cloud Monitoring alerts in `deploy/monitoring/apply.sh`

- Add a log-based counter metric `parlay_eval_snapshot_failures` matching `resource.type="cloud_run_revision"`,
  `resource.labels.service_name="${SERVICE}"`, and `jsonPayload.message="eval snapshot refresh failed"`.
- Add alert policy `"Parlay Club — HTTP 429s"`:
  - Metric: `run.googleapis.com/request_count` with `metric.label.response_code="429"` (not
    `response_code_class="4xx"`).
  - Alignment: `300s`, `ALIGN_SUM` / `REDUCE_SUM`, `COMPARISON_GT`, `thresholdValue: 0` (`>= 1` in 5m).
- Add alert policy `"Parlay Club — Eval Snapshot Failures"`:
  - Metric: `logging.googleapis.com/user/parlay_eval_snapshot_failures`.
  - Alignment: `900s`, `ALIGN_SUM` / `REDUCE_SUM`, `COMPARISON_GT`, `thresholdValue: 1` (`>= 2` in 15m, catching
    repeated failures across the 5-minute cooldown without paging on a single transient blip).
- Update `apply.sh`'s usage comment and add unit tests in `deploy/monitoring/monitoring_test.go` parsing and validating
  both the metric heredoc and policy definitions.

## Verification

- `go test -short ./...`, `go test -race ./internal/eval/... ./internal/refresh/... ./deploy/monitoring/...`,
  `golangci-lint run ./...`, and `shellcheck deploy/monitoring/apply.sh`.
- **Save-timeout isolation:** Unit test in `internal/eval/cache_test.go` with a short `ReplayTimeout` (e.g. 40ms) where
  `loadSlate` finishes right before the deadline (or takes 35ms) and `UpsertEvalSnapshot` runs after `ReplayTimeout` has
  elapsed, verifying the snapshot persists under `SaveTimeout`.
- **Shutdown cancellation on save:** Unit test verifying that canceling the parent `ctx` cancels `UpsertEvalSnapshot`
  even when `SaveTimeout` has time remaining.
- **Failure backoff lifecycle:** Unit tests in `internal/refresh/eval_snapshot_test.go` verifying:
  - A failed `Kick()` eval refresh prevents retries for 5 minutes from failure time.
  - Advancing the fake clock past 5 minutes retries and, on success, clears backoff.
  - `Shutdown` cancellation does not record backoff.
  - `ClearBackoff()` clears `EvalSnapshotSource`.
- **Monitoring manifests:** Unit tests in `deploy/monitoring/monitoring_test.go` asserting
  `parlay_eval_snapshot_failures` filter/descriptor, HTTP 429 alert filter (`response_code="429"`, threshold `> 0` in
  `300s`), and eval snapshot failure alert (`> 1` in `900s`).

## Risks

- **Longer replay timeout on a genuinely wedged replay:** Raising the replay deadline from 45s to 90s allows one slow
  run to hold CPU longer before aborting. Mitigated by per-game pacing (`15ms`), singleflight/atomic `evalRunning`
  coalescing, and the 5-minute failure cooldown (and superseded long-term by `eval-per-game-cache`).
- **Alert noise on Cloud Run scale-to-zero / transient blips:** The eval failure alert requires `>= 2` failures in 15m
  (across a 5m cooldown), filtering single blips; the HTTP 429 alert only fires on Cloud Run saturation aborts since
  application handlers never return 429.
- **`apply.sh` must be run manually against GCP after deploy:** Document in closeout/deploy notes to run
  `deploy/monitoring/apply.sh` so the new policies are provisioned in production.

## TODO

### Phase 1: Split replay/save timeouts and add eval failure backoff

Complexity: low (local changes following the existing backoff and option patterns in `internal/eval` and
`internal/refresh`)

Risk: low (bounded to background eval refresh timing and shutdown-safe save context, with full unit-test coverage)

- [x] Add `WithReplayTimeout` (default 90s) and `WithSaveTimeout` (default 10s) to `eval.SnapshotCache` in
      `internal/eval/cache.go` so replay and `UpsertEvalSnapshot` use separate timeouts derived from the caller's
      shutdown-aware context, with unit tests in `internal/eval/cache_test.go` covering save-after-replay-near-deadline
      and parent-context shutdown cancellation.
- [x] Add `EvalSnapshotSource = "eval:snapshot"` and 5-minute failure backoff to `triggerEvalSnapshot` /
      `refreshEvalSnapshot` in `internal/refresh/refresh.go` (using `s.now()` at failure time, skipping backoff on
      shutdown, clearing on success and `ClearBackoff()`), update `internal/refresh/eval_snapshot_test.go` to cover
      cooldown, recovery, and shutdown behavior, and update `docs/concepts/data-refresh.md` (step 6 under `## One pass`)
      to reflect the 90s replay / 10s save timeouts and 5-minute failure backoff.

### Phase 2: Add Cloud Monitoring alerts for HTTP 429s and eval snapshot failures

Complexity: low (mirrors existing log-based metrics and threshold policies in `deploy/monitoring/apply.sh`)

Risk: low (additive monitoring config verified by Go manifest tests and `shellcheck`, zero runtime impact)

- [x] Add `parlay_eval_snapshot_failures` log-based metric and the `"Parlay Club — HTTP 429s"` (`response_code="429"`,
  `>= 1` in 5m) and `"Parlay Club — Eval Snapshot Failures"` (`>= 2` in 15m) alert policies to
  `deploy/monitoring/apply.sh`, with manifest validation tests in `deploy/monitoring/monitoring_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
