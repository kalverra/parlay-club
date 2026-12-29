# Phase 1: Phase 1: One evaluator for the pages

## Done

### Task 1: Add `progress.Week` with per-game fair references and a benchmark. Move the slip page…

- Made `analyzer.FairProbResolver` group odds by game ID and build sharp/line benchmarks per game on first use.
- Added `progress.Week` (`NewWeek`, `Game`, `Evaluate`) and `SlipEvaluation.EarliestLiveKickoff`; deleted `progress.EvaluateSlipFromGames`.
- Moved the slip page (`buildSlipPage`), group overview (`buildGroupOverviewPage`), and Live (`buildLiveSlipCard` via `progressByWeek`) to `progress.Week`.
- Verified `analyzer.FairProbsFromReview` matched `progress.NewWeek` across all 24 legs in all 4 sandbox stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`), then deleted `analyzer.FairProbsFromReview`.
- Added `BenchmarkWeekEvaluateSlipPage` (~4.85 ms/op, ~8.0 MB/op for 16 games / ~10,496 odds rows / 4 legs across 3 games) and `TestLiveChanceParityAcrossPages` covering 50/50 market (-150 leg -> 50%), live score change parity, and nil-odds fallback (60%).

### Task 2: Show only the viewer's own ticket for a Versus slip on This week, with tests for a…

- Updated `buildGroupOverviewPage` in `internal/web/home.go` to filter `ws.Visible` with `legsForUser(ws.Visible, in.ViewerID)` when `ws.Slip.Mode.IsVersus()`, so Versus spotlight cards evaluate only the viewer's ticket and hide the live bar when the viewer has no legs.
- Added the `"versus spotlight evaluates only the viewer ticket"` subtest in `internal/web/home_overview_test.go` covering a slip member with legs (50% instead of combined 25%), a slip member with no legs (no live bar, status line preserved), and a non-member (no live bar, status line preserved).
- Updated the `/groups/{id}/week` spotlight description in `docs/concepts/groups.md` to document Versus ticket scoping.
- Verified with `go test -short ./internal/web -run 'TestBuildGroupOverviewPageStates|TestGroupWeekSpotlightLiveProgress'` and `good-vibes docs lint` (0 errors).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- Task 2 can update the Versus spotlight card in `internal/web/home.go` to pass only the viewer's legs to `weekEval.Evaluate(...)` on Versus slips.
- Phase 2 can replace `internal/refresh/live_snapshots.go`'s duplicate `indexGamesAndBoxes` and `evaluateSlipForSnapshots` with `progress.Week`, using `eval.EarliestLiveKickoff` and `week.Game(gameID)`.

### Task 2

- Phase 2 can move `internal/refresh/live_snapshots.go` to `progress.Week` (merging its two load paths) and add the snapshot half of the parity test, plus update `docs/reference/odds-math.md`.

## Files touched

- `docs/concepts/groups.md`
- `internal/analyzer/fair_ref.go`
- `internal/analyzer/fair_ref_test.go`
- `internal/progress/slip.go`
- `internal/progress/slip_test.go`
- `internal/web/home.go`
- `internal/web/home_overview_test.go`
- `internal/web/live.go`
- `internal/web/live_chance_parity_test.go`
- `internal/web/slips.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/concepts/groups.md, generate 500ms, mod 0s, lint changed: internal/web/home_overview_test.go, test 6.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
