## Done

- Added `CategoryDefense` (`"defense"`, label `"Defense"`) to `Categories`, `tabCategories`, `foldCategory`, `narrowCategory`, and `playerCategories` across `internal/board/board.go` and `internal/board/player.go` (renamed `isOffensivePlayerCategory` to `isPlayerCategory`).
- Wired all 14 new canonical player prop markets into `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go`, keeping `DualBook` filtering unchanged.
- Added the 14 market constants, `MatchupDefenseRank` pass/rush splits, and `db.MarketLabel` delegation for `marketLabel` in `internal/analyzer/rules.go`, and added `baselineHold` entries (`0.08` and `0.09`) in `internal/analyzer/value.go`.
- Updated the baseline hold table in `docs/reference/analyzer-rules.md`.
- Updated `internal/board/explorer_test.go` for the new `CategoryDefense` facet key and added unit tests in `internal/board/board_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/signals_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`CategoryDefense` is now live in `board.Categories` and `board.tabCategories`; the next task should wire the 14 markets into `internal/web/` (`games.go`, `protection.go`, `research.go`, `web/templates/partials.html`), trim and update `docs/concepts/slips.md`, and verify phone-width rendering for the 8-chip category bar.
