## Done

- Added `BoostType` (`any`, `sgp`, `sgp_plus`), `BoostGoal`, `BoostLeg`, `BoostRule`, `BoostStatus`, `EvaluateBoostGoal`, and `EvaluateBoostGoalWithStake` in `internal/board/boost.go`.
- Implemented deterministic checks for minimum legs, `sgp` and `sgp_plus` game shapes (ignoring blank game IDs), required game rules (all legs for `sgp`, at least one leg otherwise), book-matched per-leg American odds floors with failing leg labels, combined odds minimums, straight vs. boosted payout previews via `parlay.Payout`, and the SGP haircut cushion heads-up note.
- Decomposed rule evaluation into small helpers (`countBoostGames`, `evalBoostShape`, `evalBoostLegFloor`, `evalBoostCombinedOdds`, `evalBoostMinCombined`, `populateBoostPayout`) to satisfy `gocyclo` and `golines`.
- Added unit tests in `internal/board/boost_test.go` covering helpers, inactive goals, `any`/`sgp`/`sgp_plus`, per-leg odds floors, required game checks, exact combined odds boundaries, empty tickets, and default/custom stake payout math.
- Verified with `golangci-lint run ./internal/board/...` (`0 issues.`) and `go test -short ./internal/board` (`PASS`).

## Deviations

- Added `EvaluateBoostGoalWithStake` alongside `EvaluateBoostGoal` so callers can pass a custom preview stake while keeping `EvaluateBoostGoal(goal, legs)` as the default entry point.
- Added `BoostRule` and book/type label helpers (`NormalizedBook`, `NormalizedType`, `BookLabel`, `BookShortLabel`, `Label`) to support rule chips and UI formatting directly.

## Open issues

None.

## Next-phase notes

Task 2 can call `EvaluateBoostGoal` and `BoostLeg.BookOdds` directly from `internal/board/optimizer.go` and `internal/board/highlights.go` to filter candidate rows and verify final leaves.
