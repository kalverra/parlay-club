## Commit

fix(boost): wire draft highlights, nil guards, and tray boost state

Fixes three final-review correctness bugs in the profit boost builder and updates living docs to match shipped behavior. Reusing `board.RowToBoostLeg` removes the nil-quote panic on single-book rows, allowing `DRAFT` slips and full-slate `OptimizeParlays` paths in highlights enables `SGP+` and 4+ leg boost combos on the pick board, and passing `#pick-state` through tray mutations keeps the Boost Goal checklist intact.

## Fixes

- Exported `board.RowToBoostLeg` in `internal/board/highlights.go` (reused in `internal/board/optimizer.go` and `internal/web/pick_boost.go`) so `attachDockBoost` safely handles nil `DK`/`FD` quotes.
- Updated `gameHighlightsView` (`internal/web/pick.go`) and `highlights` (`internal/web/slips.go`) to accept editable `DRAFT` slips (using `pickLegLimit(slip) - len(loaded.Picks.Mine)` for `remainingSlots`) and run full-slate `board.OptimizeParlays` when an active boost requires multi-game or 4+ leg construction.
- Added `hx-include="#pick-state"` to tray Sync-line, Remove, and Draft-commit forms in `web/templates/partials.html` and switched `commitDraft` (422), `updateLeg` (`case "tray"`), and `deleteLeg` (`case "tray"`) to `pickDockDataWithBoost`.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, and `docs/concepts/analyzer.md` and verified `good-vibes docs lint` reports 0 errors.
- Added `TestDraftBoostHighlightsAndTrayPreserveBoost` in `internal/web/pick_boost_test.go`.
