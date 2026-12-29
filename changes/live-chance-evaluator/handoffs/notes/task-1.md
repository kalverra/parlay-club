## Done

- Made `analyzer.FairProbResolver` group odds by game ID and build sharp/line benchmarks per game on first use.
- Added `progress.Week` (`NewWeek`, `Game`, `Evaluate`) and `SlipEvaluation.EarliestLiveKickoff`; deleted `progress.EvaluateSlipFromGames`.
- Moved the slip page (`buildSlipPage`), group overview (`buildGroupOverviewPage`), and Live (`buildLiveSlipCard` via `progressByWeek`) to `progress.Week`.
- Verified `analyzer.FairProbsFromReview` matched `progress.NewWeek` across all 24 legs in all 4 sandbox stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`), then deleted `analyzer.FairProbsFromReview`.
- Added `BenchmarkWeekEvaluateSlipPage` (~4.85 ms/op, ~8.0 MB/op for 16 games / ~10,496 odds rows / 4 legs across 3 games) and `TestLiveChanceParityAcrossPages` covering 50/50 market (-150 leg -> 50%), live score change parity, and nil-odds fallback (60%).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 2 can update the Versus spotlight card in `internal/web/home.go` to pass only the viewer's legs to `weekEval.Evaluate(...)` on Versus slips.
- Phase 2 can replace `internal/refresh/live_snapshots.go`'s duplicate `indexGamesAndBoxes` and `evaluateSlipForSnapshots` with `progress.Week`, using `eval.EarliestLiveKickoff` and `week.Game(gameID)`.
