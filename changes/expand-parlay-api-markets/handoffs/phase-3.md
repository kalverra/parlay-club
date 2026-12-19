# Phase 3: Phase 3: Pick board, analyzer baselines, and web surfaces

## Done

### Task 5: Add `CategoryDefense` and wire all 14 markets across `internal/board/board.go` and…

- Added `CategoryDefense` (`"defense"`, label `"Defense"`) to `Categories`, `tabCategories`, `foldCategory`, `narrowCategory`, and `playerCategories` across `internal/board/board.go` and `internal/board/player.go` (renamed `isOffensivePlayerCategory` to `isPlayerCategory`).
- Wired all 14 new canonical player prop markets into `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go`, keeping `DualBook` filtering unchanged.
- Added the 14 market constants, `MatchupDefenseRank` pass/rush splits, and `db.MarketLabel` delegation for `marketLabel` in `internal/analyzer/rules.go`, and added `baselineHold` entries (`0.08` and `0.09`) in `internal/analyzer/value.go`.
- Updated the baseline hold table in `docs/reference/analyzer-rules.md`.
- Updated `internal/board/explorer_test.go` for the new `CategoryDefense` facet key and added unit tests in `internal/board/board_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/signals_test.go`.

### Task 6: Wire the 14 markets across `internal/web/games.go` (`propMarketRank`)…

- Wired all 14 new canonical player prop markets into `propMarketRank` in `internal/web/games.go`, matching `board.marketRank` ordering.
- Delegated `isProtectionEligibleLeg` in `internal/web/protection.go` to `db.IsPlayerMarket` (keeping `ANYTIME_TD`'s `YES`/empty side rule) and updated `inferLegPosition` for QB (`PASS_ATT`, `PASS_COMP`, `PASS_INT`, `PASS_RUSH_YDS`), RB (`RUSH_TDS`, `LONGEST_RUSH`), and K (`FG_MADE`, `XP_MADE`).
- Updated `buildNFLverseResearchGameLog`, `positionPrimaryMarkets` (including defensive positions), `defaultResearchMarket`, and `buildMarketOptions` in `internal/web/research.go` for the 5 reusable nflverse markets and all 23 canonical prop markets.
- Added the 14 markets to the manual leg form `<select name="market_type">` in `web/templates/partials.html`.
- Updated `docs/concepts/slips.md` (Legs table, Defense chip, segmented bar summary) and trimmed prose to 713 lines, under its 725-line budget; `good-vibes docs lint` passes with 0 errors.
- Added unit and template tests in `internal/web/market_wiring_unit_test.go` covering protection eligibility, position inference, pill ranking, nflverse fallback markets, defensive research options, and `leg-form` rendering.

## Deviations

### Task 6

- `internal/web/research.go` names the nflverse series builder `buildNFLverseResearchGameLog` rather than `buildNFLversePlayerGames`; updated that function and guarded `positionPrimaryMarkets` lookups against keys absent from `nflverse_player_weeks`.

## Open issues

None.

## Next-phase notes

### Task 5

`CategoryDefense` is now live in `board.Categories` and `board.tabCategories`; the next task should wire the 14 markets into `internal/web/` (`games.go`, `protection.go`, `research.go`, `web/templates/partials.html`), trim and update `docs/concepts/slips.md`, and verify phone-width rendering for the 8-chip category bar.

### Task 6

Phase 4 can now expand `internal/eval/picks/types.go` (delegating `isPlayerPropMarket` to `db.IsPlayerMarket`, adding defensive position codes), extend `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 reusable nflverse columns (`PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, `REC_TDS`), update `docs/reference/external-picks.md`, and add end-to-end CSV/backtest tests.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/rules.go`
- `internal/analyzer/signals_test.go`
- `internal/analyzer/value.go`
- `internal/analyzer/value_test.go`
- `internal/board/board.go`
- `internal/board/board_test.go`
- `internal/board/explorer_test.go`
- `internal/board/player.go`
- `internal/web/games.go`
- `internal/web/market_wiring_unit_test.go`
- `internal/web/protection.go`
- `internal/web/research.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 500ms, mod 0s, lint 11.1s, test 2.4s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
