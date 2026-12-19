## Done

- Added the 14 new canonical player prop markets (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `db.IsPlayerMarket` and `db.MarketLabel` in `internal/db/odds.go`.
- Delegated `knownMarket` in `internal/seed/seed.go` to `db.IsPlayerMarket` for player prop markets instead of maintaining a duplicate list.
- Expanded `TestIsPlayerMarket` and `TestMarketLabel` in `internal/db/odds_test.go` to cover all 23 player markets and added `TestLoadAcceptsExpandedPlayerPropMarkets` in `internal/seed/seed_test.go` covering all 14 new markets.
- Extracted `resolveArchivedGamePlayer` from `resolvePlayer` in `internal/eval/picks/evaluate.go` to clear the pre-existing `gocyclo` lint failure (complexity 31 > 30).

## Deviations

Fixed a pre-existing `gocyclo` issue in `internal/eval/picks/evaluate.go` (`resolvePlayer`) reported by the lint gate.

## Open issues

None.

## Next-phase notes

`internal/db.IsPlayerMarket` and `internal/db.MarketLabel` now recognize all 23 canonical player prop markets, so downstream Parlay API ingest, grading, progress, board, analyzer, web, and external picks tasks can rely on them directly.
