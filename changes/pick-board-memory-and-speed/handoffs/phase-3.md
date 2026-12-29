# Phase 3: Phase 3: Bound market eval memory and CPU during background refresh

## Done

### Task 5: Audit `EvaluateSlate` (`internal/eval`) to drop unused sharp/quote maps from…

- Audited `EvaluateSlate` (`internal/eval`) and replaced `analyzer.ReviewSlip` / `analyzer.TicketHoldPct` calls in `parlays.go` and `policies.go` with `ticketHoldPctFromLegs` (reading precomputed `EvaluatedLeg.HoldPct` / baseline hold) plus `analyzer.Lint`, `analyzer.ScoreParlay`, and the new exported `analyzer.ParlayLetter`, keeping a narrow fallback to `analyzer.GradeLeg` only for ungraded synthetic test slates that still carry sharp/quote maps.
- Cleared `Game.Sharp`, `Game.SharpByLine`, and `Game.Quotes` at the end of `evaluateFinalGame` (`internal/eval/loader.go`) and removed those serialized map slices from `cachedAnalyzerGame` (`internal/eval/game_cache.go`) so neither RAM nor `eval_game_cache` retains decoded sharp/quote maps across the full slate.
- Added `EvaluateSlateWithContext` (`internal/eval/eval.go`) with per-game/per-week `ctx.Err()` checks and `runtime.Gosched()` cooperative yields across linter correlations, pair discovery, policy backtests, and parlay grade summaries.
- Extended `replayCtx` in `SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) to cover both `loadSlate` and `EvaluateSlateWithContext` under one combined deadline while keeping `saveCtx` derived from the parent `ctx`, and scoped `slate` inside a closure so it can be collected before JSON marshaling and persistence.
- Updated `TestLoadMarketSlateCachedParity` and added `TestEvaluateSlateWithContextCancellation` and `TestSnapshotCacheCombinedReplayAndEvaluateDeadline` (`go test -race ./internal/eval ./internal/analyzer` passed).

### Task 6: Update `refresh.Service.RunKick` (`internal/refresh/refresh.go`) so a pass that ran…

- Added `trackNFLverseRun` and `maybeRefreshEval` in `internal/refresh/refresh.go` so `RunKick` records whether `nflverse:season:{year}` ran in the current pass (via an `atomic.Bool` wrapper on the source's `run` closure) and skips `refreshEvalSnapshotSync` on that pass, leaving async `Kick()` unchanged.
- Extracted unexported `runPrefill` returning `(PrefillReport, bool, error)` and updated `maybeRunGameDayPrefill` to return `(ran, nflverseRan)` so a `RunKick` pass that executes game-day pre-fill also defers `eval:snapshot` when pre-fill ran `nflverse`.
- Added `TestRunKickDefersEvalWhenNFLverseRuns` and `TestRunKickDefersEvalWhenPrefillRunsNFLverse` in `internal/refresh/run_test.go`.
- Updated `docs/concepts/data-refresh.md` to document that `RunKick` defers the eval snapshot refresh after an nflverse season sync pass.

## Deviations

### Task 5

- Exported `analyzer.ParlayLetter` (`internal/analyzer/parlay.go`) to reuse the existing grade thresholds instead of duplicating them in `internal/eval/parlays.go`.
- Kept a narrow fallback in `gradeSampledParlay` when `Report.Value.Tag == ""` and a game still carries sharp/quote maps so `TestParlayGradeSummaryMathAndDeterminism` keeps passing without altering test expectations.
- Did not bump `SnapshotVersion` (`"v2"`) because `encoding/json` ignores unknown `sharp`/`sharp_by_line`/`quotes` keys when decoding older `eval_game_cache` payloads and `TestSnapshotCacheV1SnapshotInvalidatedByV2` asserts `SnapshotVersion == "v2"`.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 updates `refresh.Service.RunKick` (`internal/refresh/refresh.go`) to defer `refreshEvalSnapshotSync` on passes that ran `sync_nflverse` and updates `docs/concepts/data-refresh.md`.

### Task 6

All tasks in Phase 3 are complete.

## Files touched

- `docs/concepts/data-refresh.md`
- `internal/analyzer/parlay.go`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/eval/eval.go`
- `internal/eval/game_cache.go`
- `internal/eval/game_cache_test.go`
- `internal/eval/loader.go`
- `internal/eval/pairs.go`
- `internal/eval/parlays.go`
- `internal/eval/policies.go`
- `internal/refresh/refresh.go`
- `internal/refresh/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/data-refresh.md, generate 400ms, mod 0s, lint 5.9s, test 6.2s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
