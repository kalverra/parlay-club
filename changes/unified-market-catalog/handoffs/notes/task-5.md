## Done

- Aliased all 28 `market*` constants in `internal/analyzer/rules.go` to `internal/market` constants, delegated `MatchupDefenseRank` to `market.DefenseEPASplit`, delegated `marketLabel` to `market.ShortLabel` (removing the `internal/db` import), and removed the stale `isPlayerPropMarket` helper.
- Replaced `isComboPlayerPropMarket` in `internal/analyzer/combo_rules.go` with `market.IsPlayer` so duplicate selection, duplicate player milestone, and opposite-side checks cover all 23 player prop markets.
- Added `TestCheckComboConflict_PreviouslyMissedPlayerProps` in `internal/analyzer/combo_rules_test.go` covering duplicate selection, duplicate player milestone, and opposite-side Over/Under findings across all 14 previously missed player prop markets.
- Verified `go test ./internal/analyzer/...` passes with zero regressions.

## Deviations

Kept the unexported `market*` constant names in `internal/analyzer/rules.go` as aliases to `market.*` (matching `internal/ingest/odds/lines.go`) so untouched analyzer files (`lint.go`, `value.go`, `correlation.go`, `fair_ref.go`, and tests) did not need churn in this task.

## Open issues

None.

## Next-phase notes

Task 6 can now migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to `internal/market`.
