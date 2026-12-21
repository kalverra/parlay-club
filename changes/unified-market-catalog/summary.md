---
slug: unified-market-catalog
run: 20261221-204419-unified-market-catalog
outcome: done
generated: 2026-12-21T20:59:07Z
---

# Run summary: unified-market-catalog

## Outcome

- Status: done
- Branch: unified-market-catalog
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 9 of 9
- Phases: 4
- Checkpoints: 10
- Duration: 13m19s
- Cost: $—
- Fresh input tokens: 829959
- Cache read tokens: 6509676
- Cache write tokens: 0
- Output tokens: 102873

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 5986568 | $— |
| gemini-4-neon-medium | 1455940 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 9m6s | 68% |
| Gate checks | 1m58s | 15% |
| Review | 2m13s | 17% |
| Other | 2s | 0% |

## Phases

### Phase 1: Create `internal/market` catalog and wire `internal/db`

Tasks:

- [x] Create `internal/market` with canonical IDs, `Kind`, `Category`, `EPASplit`, `BoxStats`, `Spec` registry, lookup/query helpers, provider alias/enrichment helpers, segment unit & protection helpers, and comprehensive completeness/invariant tests in `internal/market/catalog_test.go`.
- [x] Delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` in `internal/db/odds.go` to `internal/market` and verify `internal/db` tests pass unchanged.

Phase totals: 2 checkpoints, 2m39s, $—, 1580379 input / 28086 output / 1404038 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Create `internal/market` with canonical IDs, `Kind`, `Category`, `EPASplit`…

- Created `internal/market/catalog.go` with canonical IDs for all 27 markets plus `OTHER`, `Kind`, `Category`, `EPASplit`, `BoxStats`, and the declarative `Spec` registry indexed at `init()`.
- Added lookup and query helpers (`Lookup`, `All`, `PlayerPropIDs`, `IsKnown`, `IsPlayer`, `IsProp`, `IsTeam`, `ShortLabel`, `SectionHeading`, `CategoryOf`, `DisplayRank`, `ProminenceScale`, `ProgressSegmentUnit`, `DefenseEPASplit`, `InferredPosition`, `IsProtectionEligible`, `OddsAPIKey`, `OddsAPIFallbackKeys`, `ParlayPropsRequestParam`, `ResolvePropAlias`, `AnytimeTDCount`, `PlayerStat`).
- Added `internal/market/catalog_test.go` covering completeness across all 28 specs and 23 player props, uniqueness of IDs/ranks/aliases, exact 10-market Odds API fallback keys, `TARGETS` exclusion from Odds API enrichment, `ParlayPropsRequestParam` round-trip resolution, query helpers, protection eligibility, high-line segment thresholds, and box-score stat extraction.
- Verified with `go test -v ./internal/market/...` (5/5 tests pass).

### Task 2: Delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` in…

- Delegated `IsPlayerMarket` and `MarketLabel` in `internal/db/odds.go` to `market.IsPlayer` and `market.ShortLabel` (renaming parameters from `market` to `marketType` to avoid shadowing the imported package).
- Simplified `IsPropRow` and `IsPropLeg` in `internal/db/odds.go` to use `market.IsProp` instead of repeating `"TEAM_TOTAL"` and `IsPlayerMarket` checks.
- Verified with `go test -short ./internal/db/...` (passed in 1.027s).

### Phase 2: Migrate `internal/ingest/odds` and `internal/grader`

Tasks:

- [x] Migrate `internal/ingest/odds/lines.go` and `internal/ingest/odds/props.go` (`Market*` constants, `eventPropsMarkets`, `propsMarkets`, `propMarketAliases`, `APIMarketKey`) to `internal/market`, keeping the 10-market Odds API fallback and `TARGETS` exclusion exact, and verify with `internal/ingest/odds` tests.
- [x] Migrate `internal/grader/grader.go` (`GradeLeg`, `PlayerMarketStat`, `AnytimeTDCount`) to adapt `espn.PlayerBoxStats` to `market.BoxStats` and delegate to `internal/market`, verifying with `internal/grader` tests.

Phase totals: 2 checkpoints, 2m47s, $—, 1782416 input / 21530 output / 1625920 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Migrate `internal/analyzer` and `internal/progress`

Tasks:

- [x] Migrate `internal/analyzer/rules.go` and `internal/analyzer/combo_rules.go` to `internal/market` (`MatchupDefenseRank`, constants, and replacing `isPlayerPropMarket` / `isComboPlayerPropMarket` with `market.IsPlayer`), adding regression tests in `internal/analyzer/combo_rules_test.go` covering duplicate selection, duplicate milestone, and opposite-side findings on the 14 previously missed prop markets.
- [x] Migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to `internal/market` (keeping live-probability `propSpecs` and situational multipliers in `internal/progress`) and verify with `internal/progress` tests.

Phase totals: 2 checkpoints, 2m13s, $—, 1092214 input / 17498 output / 958199 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Migrate `internal/analyzer/rules.go` and `internal/analyzer/combo_rules.go` to…

- Aliased all 28 `market*` constants in `internal/analyzer/rules.go` to `internal/market` constants, delegated `MatchupDefenseRank` to `market.DefenseEPASplit`, delegated `marketLabel` to `market.ShortLabel` (removing the `internal/db` import), and removed the stale `isPlayerPropMarket` helper.
- Replaced `isComboPlayerPropMarket` in `internal/analyzer/combo_rules.go` with `market.IsPlayer` so duplicate selection, duplicate player milestone, and opposite-side checks cover all 23 player prop markets.
- Added `TestCheckComboConflict_PreviouslyMissedPlayerProps` in `internal/analyzer/combo_rules_test.go` covering duplicate selection, duplicate player milestone, and opposite-side Over/Under findings across all 14 previously missed player prop markets.
- Verified `go test ./internal/analyzer/...` passes with zero regressions.

### Task 6: Migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to…

- Replaced local `propSegmentUnit` in `internal/progress/props.go` with `market.ProgressSegmentUnit`.
- Replaced hardcoded market string literals in `propSpecs`, `discreteCountUnits`, `evaluatePlayerProp`, `evaluateAnytimeTD`, and `uniformSegments` with `internal/market` constants, renaming shadowed `market` parameters to `marketID`.
- Kept live-probability `propSpecs` parameters (`cv`, `monotonic`, unit) and situational multipliers in `internal/progress`.
- Verified `go test ./internal/progress/...` passes unchanged.

### Phase 4: Migrate `internal/board`, `internal/web`, `internal/seed`, and `internal/eval/picks`

Tasks:

- [x] Migrate `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go` to `internal/market` and verify `internal/board` tests pass unchanged.
- [x] Migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and `inferLegPosition` (`internal/web/protection.go`), and `buildMarketOptions` (`internal/web/research.go`) to `internal/market`, verifying `internal/web` tests pass unchanged.
- [x] Migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in `internal/eval/picks/types.go` to `internal/market`, verifying `internal/seed` and `internal/eval/picks` tests pass unchanged.

Phase totals: 4 checkpoints, 5m9s, $—, 2709195 input / 31765 output / 2385794 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Migrate `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore`…

- Migrated `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go` to delegate to `internal/market` (`CategoryOf`, `SectionHeading`, `DisplayRank`, `ProminenceScale`, and `market.AnytimeTD`).
- Renamed the local parameter `market` to `m` in those four functions to avoid shadowing the imported `internal/market` package.
- Preserved all existing fallback behavior (`CategoryLines` default, `db.MarketLabel` fallback for headings, `100.0` default prominence scale, and implied-probability prominence for `ANYTIME_TD` and nil lines).
- Verified `go test -v ./internal/board/...` passes unchanged.

### Task 8: Migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and…

- Migrated `propMarketRank` in `internal/web/games.go` to delegate to `market.DisplayRank`.
- Migrated `isProtectionEligibleLeg` and `inferLegPosition` in `internal/web/protection.go` to delegate to `market.IsProtectionEligible` and `market.InferredPosition`, removing the unused `strings` import.
- Migrated `buildMarketOptions` in `internal/web/research.go` to iterate `market.PlayerPropIDs()` instead of a hardcoded slice.
- Verified `go test -short ./internal/web/...` passes unchanged.

### Task 9: Migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in…

- Migrated `knownMarket` in `internal/seed/seed.go` to delegate to `market.IsKnown`.
- Aliased the 27 `Market*` constants in `internal/eval/picks/types.go` to `internal/market` constants and removed the unused `internal/db` import.
- Migrated `isValidMarket` (excluding `market.Other`), `isPlayerPropMarket`, and `isTeamMarket` in `internal/eval/picks/types.go` to delegate to `market.Lookup`, `market.IsPlayer`, and `market.IsTeam`.
- Renamed the local parameter `market` to `m` in those three helpers to avoid shadowing the imported `internal/market` package.
- Verified `go test -short ./internal/seed/... ./internal/eval/picks/...` passes unchanged.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
