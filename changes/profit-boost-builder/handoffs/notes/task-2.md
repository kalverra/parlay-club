## Done

- Added `Boost *BoostGoal` to `board.OptimizeOptions` in `internal/board/optimizer.go`, raising `TargetLegs` to at least `Boost.MinLegs` (defaulting to 3 for `sgp_plus` and 2 otherwise when unset), locking `SameGameOnly` and `RequiredGameID` for `sgp`, and using `MaxPerGame = 2` for `sgp_plus`.
- Filtered candidate rows and existing `SlipLegs` by book-matched `MinLegOdd` before pool selection, seeded `RequiredGameID` and `sgp_plus` game pairs in `buildOptimizerPool`, and checked `EvaluateBoostGoal` at DFS leaves and in `scoreOptimizerCombo` so only Red-conflict-free qualifying combos enter `topLeaves` and return book-matched `CombinedOdds`.
- Added `Boost *BoostGoal` to `board.HighlightOptions` in `internal/board/highlights.go` with helpers `resolveHighlightBoost`, `scoreHighlightRows`, `rowBookOdds`, `rowToBoostLeg`, and `meetsBoostMinLegOdd` to filter candidate rows, allow 3-leg `sgp_plus` combos even in `RiskSafe` mode, and require `EvaluateBoostGoal(...).Eligible` on returned combos.
- Added unit tests in `internal/board/optimizer_test.go` and `internal/board/highlights_test.go` covering `sgp`, `sgp_plus`, partial `SlipLegs` completion, `TargetLegs` bumping, book-matched `DK`/`FD` `MinLegOdd` floors, `RequiredGameID`, and impossible constraints.
- Verified with `go test -short ./internal/board` (`PASS`) and `golangci-lint run ./internal/board/...` (`0 issues.`).

## Deviations

None.

## Open issues

- `board.SuggestionOptions` in `internal/board/suggestions.go` does not yet forward `Boost *BoostGoal`; Phase 2 can pass it through when wiring `internal/web/pick.go` highlights.

## Next-phase notes

- Add `Boost *BoostGoal` to `board.SuggestionOptions` if `internal/web/pick.go` keeps dispatching through `board.Suggestions`.
- Reuse `EvaluateBoostGoal` and `BoostStatus` in the pick dock, tray, and highlights templates.
