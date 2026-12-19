## Done

- Added the 14 canonical market constants (`MarketPassComp`, `MarketPassAtt`, `MarketPassInt`, `MarketPassRushYds`, `MarketLongestRush`, `MarketRushTds`, `MarketTargets`, `MarketLongestRec`, `MarketRecTds`, `MarketFGMade`, `MarketXPMade`, `MarketSacks`, `MarketSoloTackles`, `MarketTacklesAssists`) in `internal/ingest/odds/props.go`.
- Expanded `propsMarkets` and `propMarketAliases` with all 14 new markets, book-specific aliases, and the newly observed `RUSH_REC_YDS` aliases while leaving `eventPropsMarkets` and `apiMarketKeys` unchanged.
- Added `isAltMarketKey` in `internal/ingest/odds/props.go` so `_alternate` and `_milestones` market-key suffixes set `isAltTag = true` when picking the primary line while keeping `isAllowedPropType` filtering DFS non-standard rows.
- Synced `week9PropMarkets` in `internal/sandbox/registry.go` to mirror `propsMarkets`, updated `docs/reference/data-sources.md` (bulk props, alias table, suffix alt-tag rule, and budget note), and added unit tests in `internal/ingest/odds/props_test.go` and `internal/sandbox/sandbox_test.go`.

## Deviations

Updated existing "unknown market" test rows in `internal/ingest/odds/props_test.go` from `player_sacks` to `player_fantasy_points` because `player_sacks` is now a mapped canonical market.

## Open issues

None.

## Next-phase notes

Parlay API `/props` now parses all 23 player prop markets plus `TEAM_TOTAL` and keeps `eventPropsMarkets` / `APIMarketKey` unchanged for The Odds API. Phase 2 can wire ESPN box-score and game-log parsing, grading, and live progress for all 14 new markets using the new `odds.Market*` constants.

## Commit

feat(odds): expand Parlay API prop markets and aliases

Adds the 14 new canonical player prop markets and book-specific aliases to the flat-cost Parlay API /props request while leaving The Odds API fallback and enrichment lists unchanged. Marks _alternate and _milestones suffixes as alt-tagged so main lines stay primary, syncs the sandbox mirror, and updates data-sources docs.
