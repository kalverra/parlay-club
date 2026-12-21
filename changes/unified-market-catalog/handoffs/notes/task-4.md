## Done

- Migrated `GradeLeg` and `gradePlayerProp` in `internal/grader/grader.go` to use `internal/market` constants (`market.Spread`, `market.ML`, `market.Total`, `market.TeamTotal`, `market.Other`, `market.AnytimeTD`) and `market.IsPlayer`.
- Added `toMarketBoxStats(p espn.PlayerBoxStats) market.BoxStats` in `internal/grader/grader.go` to adapt ESPN box scores to the pure `market.BoxStats` struct.
- Delegated `AnytimeTDCount` and `PlayerMarketStat` in `internal/grader/grader.go` to `market.AnytimeTDCount` and `market.PlayerStat`.
- Verified `go test -v -short ./internal/grader/...` passes with all existing game, team, player prop, multi-TD, and expanded market cases green.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can now migrate `internal/analyzer/rules.go`, `internal/analyzer/combo_rules.go`, and `internal/progress/props.go` to `internal/market`.

## Commit

refactor(grader): delegate market lookups to internal/market

Removes the duplicate market switch and string literals from the grader so stat extraction and market classification stay defined in the unified catalog.
