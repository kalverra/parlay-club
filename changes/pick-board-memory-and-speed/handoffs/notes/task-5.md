## Done

- Audited `EvaluateSlate` (`internal/eval`) and replaced `analyzer.ReviewSlip` / `analyzer.TicketHoldPct` calls in `parlays.go` and `policies.go` with `ticketHoldPctFromLegs` (reading precomputed `EvaluatedLeg.HoldPct` / baseline hold) plus `analyzer.Lint`, `analyzer.ScoreParlay`, and the new exported `analyzer.ParlayLetter`, keeping a narrow fallback to `analyzer.GradeLeg` only for ungraded synthetic test slates that still carry sharp/quote maps.
- Cleared `Game.Sharp`, `Game.SharpByLine`, and `Game.Quotes` at the end of `evaluateFinalGame` (`internal/eval/loader.go`) and removed those serialized map slices from `cachedAnalyzerGame` (`internal/eval/game_cache.go`) so neither RAM nor `eval_game_cache` retains decoded sharp/quote maps across the full slate.
- Added `EvaluateSlateWithContext` (`internal/eval/eval.go`) with per-game/per-week `ctx.Err()` checks and `runtime.Gosched()` cooperative yields across linter correlations, pair discovery, policy backtests, and parlay grade summaries.
- Extended `replayCtx` in `SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) to cover both `loadSlate` and `EvaluateSlateWithContext` under one combined deadline while keeping `saveCtx` derived from the parent `ctx`, and scoped `slate` inside a closure so it can be collected before JSON marshaling and persistence.
- Updated `TestLoadMarketSlateCachedParity` and added `TestEvaluateSlateWithContextCancellation` and `TestSnapshotCacheCombinedReplayAndEvaluateDeadline` (`go test -race ./internal/eval ./internal/analyzer` passed).

## Deviations

- Exported `analyzer.ParlayLetter` (`internal/analyzer/parlay.go`) to reuse the existing grade thresholds instead of duplicating them in `internal/eval/parlays.go`.
- Kept a narrow fallback in `gradeSampledParlay` when `Report.Value.Tag == ""` and a game still carries sharp/quote maps so `TestParlayGradeSummaryMathAndDeterminism` keeps passing without altering test expectations.
- Did not bump `SnapshotVersion` (`"v2"`) because `encoding/json` ignores unknown `sharp`/`sharp_by_line`/`quotes` keys when decoding older `eval_game_cache` payloads and `TestSnapshotCacheV1SnapshotInvalidatedByV2` asserts `SnapshotVersion == "v2"`.

## Open issues

None.

## Next-phase notes

Task 6 updates `refresh.Service.RunKick` (`internal/refresh/refresh.go`) to defer `refreshEvalSnapshotSync` on passes that ran `sync_nflverse` and updates `docs/concepts/data-refresh.md`.
