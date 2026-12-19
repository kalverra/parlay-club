# Phase 1: Phase 1: Canonical market registry, Parlay API ingest, and sandbox mirror

## Done

### Task 1: Expand `internal/db/odds.go` (`IsPlayerMarket` and `MarketLabel`) with the 14 new…

- Added the 14 new canonical player prop markets (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `db.IsPlayerMarket` and `db.MarketLabel` in `internal/db/odds.go`.
- Delegated `knownMarket` in `internal/seed/seed.go` to `db.IsPlayerMarket` for player prop markets instead of maintaining a duplicate list.
- Expanded `TestIsPlayerMarket` and `TestMarketLabel` in `internal/db/odds_test.go` to cover all 23 player markets and added `TestLoadAcceptsExpandedPlayerPropMarkets` in `internal/seed/seed_test.go` covering all 14 new markets.
- Extracted `resolveArchivedGamePlayer` from `resolvePlayer` in `internal/eval/picks/evaluate.go` to clear the pre-existing `gocyclo` lint failure (complexity 31 > 30).

### Task 2: Expand `propsMarkets` and `propMarketAliases` (plus `_alternate`/`_milestones` alt-tag…

- Added the 14 canonical market constants (`MarketPassComp`, `MarketPassAtt`, `MarketPassInt`, `MarketPassRushYds`, `MarketLongestRush`, `MarketRushTds`, `MarketTargets`, `MarketLongestRec`, `MarketRecTds`, `MarketFGMade`, `MarketXPMade`, `MarketSacks`, `MarketSoloTackles`, `MarketTacklesAssists`) in `internal/ingest/odds/props.go`.
- Expanded `propsMarkets` and `propMarketAliases` with all 14 new markets, book-specific aliases, and the newly observed `RUSH_REC_YDS` aliases while leaving `eventPropsMarkets` and `apiMarketKeys` unchanged.
- Added `isAltMarketKey` in `internal/ingest/odds/props.go` so `_alternate` and `_milestones` market-key suffixes set `isAltTag = true` when picking the primary line while keeping `isAllowedPropType` filtering DFS non-standard rows.
- Synced `week9PropMarkets` in `internal/sandbox/registry.go` to mirror `propsMarkets`, updated `docs/reference/data-sources.md` (bulk props, alias table, suffix alt-tag rule, and budget note), and added unit tests in `internal/ingest/odds/props_test.go` and `internal/sandbox/sandbox_test.go`.

## Deviations

### Task 1

Fixed a pre-existing `gocyclo` issue in `internal/eval/picks/evaluate.go` (`resolvePlayer`) reported by the lint gate.

### Task 2

Updated existing "unknown market" test rows in `internal/ingest/odds/props_test.go` from `player_sacks` to `player_fantasy_points` because `player_sacks` is now a mapped canonical market.

## Open issues

None.

## Next-phase notes

### Task 1

`internal/db.IsPlayerMarket` and `internal/db.MarketLabel` now recognize all 23 canonical player prop markets, so downstream Parlay API ingest, grading, progress, board, analyzer, web, and external picks tasks can rely on them directly.

### Task 2

Parlay API `/props` now parses all 23 player prop markets plus `TEAM_TOTAL` and keeps `eventPropsMarkets` / `APIMarketKey` unchanged for The Odds API. Phase 2 can wire ESPN box-score and game-log parsing, grading, and live progress for all 14 new markets using the new `odds.Market*` constants.

## Files touched

- `docs/reference/data-sources.md`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/eval/picks/evaluate.go`
- `internal/ingest/odds/props.go`
- `internal/ingest/odds/props_test.go`
- `internal/sandbox/registry.go`
- `internal/sandbox/sandbox_test.go`
- `internal/seed/seed.go`
- `internal/seed/seed_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint changed: internal/sandbox/sandbox_test.go, test 2.9s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
