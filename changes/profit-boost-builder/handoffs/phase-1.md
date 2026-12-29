# Phase 1: Phase 1: Pure boost goal evaluator and optimizer constraints

## Done

### Task 1: Add `BoostGoal`, `BoostType`, `BoostStatus`, and `EvaluateBoostGoal` in…

- Added `BoostType` (`any`, `sgp`, `sgp_plus`), `BoostGoal`, `BoostLeg`, `BoostRule`, `BoostStatus`, `EvaluateBoostGoal`, and `EvaluateBoostGoalWithStake` in `internal/board/boost.go`.
- Implemented deterministic checks for minimum legs, `sgp` and `sgp_plus` game shapes (ignoring blank game IDs), required game rules (all legs for `sgp`, at least one leg otherwise), book-matched per-leg American odds floors with failing leg labels, combined odds minimums, straight vs. boosted payout previews via `parlay.Payout`, and the SGP haircut cushion heads-up note.
- Decomposed rule evaluation into small helpers (`countBoostGames`, `evalBoostShape`, `evalBoostLegFloor`, `evalBoostCombinedOdds`, `evalBoostMinCombined`, `populateBoostPayout`) to satisfy `gocyclo` and `golines`.
- Added unit tests in `internal/board/boost_test.go` covering helpers, inactive goals, `any`/`sgp`/`sgp_plus`, per-leg odds floors, required game checks, exact combined odds boundaries, empty tickets, and default/custom stake payout math.
- Verified with `golangci-lint run ./internal/board/...` (`0 issues.`) and `go test -short ./internal/board` (`PASS`).

### Task 2: Extend `board.OptimizeOptions`, `OptimizeParlays`, and `SelectHighlights` in…

- Added `Boost *BoostGoal` to `board.OptimizeOptions` in `internal/board/optimizer.go`, raising `TargetLegs` to at least `Boost.MinLegs` (defaulting to 3 for `sgp_plus` and 2 otherwise when unset), locking `SameGameOnly` and `RequiredGameID` for `sgp`, and using `MaxPerGame = 2` for `sgp_plus`.
- Filtered candidate rows and existing `SlipLegs` by book-matched `MinLegOdd` before pool selection, seeded `RequiredGameID` and `sgp_plus` game pairs in `buildOptimizerPool`, and checked `EvaluateBoostGoal` at DFS leaves and in `scoreOptimizerCombo` so only Red-conflict-free qualifying combos enter `topLeaves` and return book-matched `CombinedOdds`.
- Added `Boost *BoostGoal` to `board.HighlightOptions` in `internal/board/highlights.go` with helpers `resolveHighlightBoost`, `scoreHighlightRows`, `rowBookOdds`, `rowToBoostLeg`, and `meetsBoostMinLegOdd` to filter candidate rows, allow 3-leg `sgp_plus` combos even in `RiskSafe` mode, and require `EvaluateBoostGoal(...).Eligible` on returned combos.
- Added unit tests in `internal/board/optimizer_test.go` and `internal/board/highlights_test.go` covering `sgp`, `sgp_plus`, partial `SlipLegs` completion, `TargetLegs` bumping, book-matched `DK`/`FD` `MinLegOdd` floors, `RequiredGameID`, and impossible constraints.
- Verified with `go test -short ./internal/board` (`PASS`) and `golangci-lint run ./internal/board/...` (`0 issues.`).

## Deviations

### Task 1

- Added `EvaluateBoostGoalWithStake` alongside `EvaluateBoostGoal` so callers can pass a custom preview stake while keeping `EvaluateBoostGoal(goal, legs)` as the default entry point.
- Added `BoostRule` and book/type label helpers (`NormalizedBook`, `NormalizedType`, `BookLabel`, `BookShortLabel`, `Label`) to support rule chips and UI formatting directly.

## Open issues

### Task 2

- `board.SuggestionOptions` in `internal/board/suggestions.go` does not yet forward `Boost *BoostGoal`; Phase 2 can pass it through when wiring `internal/web/pick.go` highlights.

## Next-phase notes

### Task 1

Task 2 can call `EvaluateBoostGoal` and `BoostLeg.BookOdds` directly from `internal/board/optimizer.go` and `internal/board/highlights.go` to filter candidate rows and verify final leaves.

### Task 2

- Add `Boost *BoostGoal` to `board.SuggestionOptions` if `internal/web/pick.go` keeps dispatching through `board.Suggestions`.
- Reuse `EvaluateBoostGoal` and `BoostStatus` in the pick dock, tray, and highlights templates.

## Files touched

- `internal/board/boost.go`
- `internal/board/boost_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_test.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_test.go`
- `internal/web/live_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 600ms, mod 0s, lint 9s, test 6.8s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
