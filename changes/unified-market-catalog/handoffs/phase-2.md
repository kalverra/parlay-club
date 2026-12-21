# Phase 2: Phase 2: Migrate `internal/ingest/odds` and `internal/grader`

## Done

### Task 3: Migrate `internal/ingest/odds/lines.go` and `internal/ingest/odds/props.go` (`Market*`…

- Re-exported `MarketML`, `MarketSpread`, and `MarketTotal` in `internal/ingest/odds/lines.go` from `internal/market`.
- Re-exported all 24 prop `Market*` constants in `internal/ingest/odds/props.go` from `internal/market` (preserving existing exported constant names).
- Replaced `eventPropsMarkets`, `propsMarkets`, `propMarketAliases`, and `apiMarketKeys` in `internal/ingest/odds/props.go` with `market.OddsAPIFallbackKeys()`, `market.ParlayPropsRequestParam()`, `market.ResolvePropAlias`, and `market.OddsAPIKey`.
- Renamed the shadowed `market` loop variable in `parseEventProps` to `mkt`.
- Updated `propsQuery` and `eventPropsQuery` in `internal/ingest/odds/props_test.go` and `week9PropMarkets` in `internal/sandbox/registry.go` to reflect `internal/market`'s `DisplayRank` ordering (same exact 10 fallback keys and 51 Parlay API request keys); `good-vibes verify test` passed.

### Task 4: Migrate `internal/grader/grader.go` (`GradeLeg`, `PlayerMarketStat`, `AnytimeTDCount`)…

- Migrated `GradeLeg` and `gradePlayerProp` in `internal/grader/grader.go` to use `internal/market` constants (`market.Spread`, `market.ML`, `market.Total`, `market.TeamTotal`, `market.Other`, `market.AnytimeTD`) and `market.IsPlayer`.
- Added `toMarketBoxStats(p espn.PlayerBoxStats) market.BoxStats` in `internal/grader/grader.go` to adapt ESPN box scores to the pure `market.BoxStats` struct.
- Delegated `AnytimeTDCount` and `PlayerMarketStat` in `internal/grader/grader.go` to `market.AnytimeTDCount` and `market.PlayerStat`.
- Verified `go test -v -short ./internal/grader/...` passes with all existing game, team, player prop, multi-TD, and expanded market cases green.

## Deviations

### Task 3

`market.OddsAPIFallbackKeys()` and `market.ParlayPropsRequestParam()` emit keys in `DisplayRank` order rather than the previous hand-ordered string literals; verified both key sets are identical (10 fallback keys, 51 Parlay request keys) and updated the query-helper assertions in `internal/ingest/odds/props_test.go` and `week9PropMarkets` in `internal/sandbox/registry.go`.

## Open issues

None.

## Next-phase notes

### Task 3

`internal/grader/grader.go` can now adapt `espn.PlayerBoxStats` to `market.BoxStats` and delegate `GradeLeg`, `PlayerMarketStat`, and `AnytimeTDCount` to `internal/market`.

### Task 4

Phase 3 can now migrate `internal/analyzer/rules.go`, `internal/analyzer/combo_rules.go`, and `internal/progress/props.go` to `internal/market`.

## Files touched

- `internal/grader/grader.go`
- `internal/ingest/odds/lines.go`
- `internal/ingest/odds/props.go`
- `internal/ingest/odds/props_test.go`
- `internal/sandbox/registry.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 8.5s, test 2.9s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
