## Done

- Wired all 14 new canonical player prop markets into `propMarketRank` in `internal/web/games.go`, matching `board.marketRank` ordering.
- Delegated `isProtectionEligibleLeg` in `internal/web/protection.go` to `db.IsPlayerMarket` (keeping `ANYTIME_TD`'s `YES`/empty side rule) and updated `inferLegPosition` for QB (`PASS_ATT`, `PASS_COMP`, `PASS_INT`, `PASS_RUSH_YDS`), RB (`RUSH_TDS`, `LONGEST_RUSH`), and K (`FG_MADE`, `XP_MADE`).
- Updated `buildNFLverseResearchGameLog`, `positionPrimaryMarkets` (including defensive positions), `defaultResearchMarket`, and `buildMarketOptions` in `internal/web/research.go` for the 5 reusable nflverse markets and all 23 canonical prop markets.
- Added the 14 markets to the manual leg form `<select name="market_type">` in `web/templates/partials.html`.
- Updated `docs/concepts/slips.md` (Legs table, Defense chip, segmented bar summary) and trimmed prose to 713 lines, under its 725-line budget; `good-vibes docs lint` passes with 0 errors.
- Added unit and template tests in `internal/web/market_wiring_unit_test.go` covering protection eligibility, position inference, pill ranking, nflverse fallback markets, defensive research options, and `leg-form` rendering.

## Deviations

- `internal/web/research.go` names the nflverse series builder `buildNFLverseResearchGameLog` rather than `buildNFLversePlayerGames`; updated that function and guarded `positionPrimaryMarkets` lookups against keys absent from `nflverse_player_weeks`.

## Open issues

None.

## Next-phase notes

Phase 4 can now expand `internal/eval/picks/types.go` (delegating `isPlayerPropMarket` to `db.IsPlayerMarket`, adding defensive position codes), extend `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 reusable nflverse columns (`PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, `REC_TDS`), update `docs/reference/external-picks.md`, and add end-to-end CSV/backtest tests.

## Commit

feat(web): wire 14 new prop markets across web UI

Exposes the expanded Parlay API player prop markets in game prop cards, protection eligibility, research market lists/options, and the manual leg form so users can pick and inspect them consistently. Also updates slips docs within their line budget.
