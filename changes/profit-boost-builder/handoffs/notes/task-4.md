## Done

- Added `Boost *BoostGoal` to `board.SuggestionOptions` in `internal/board/suggestions.go` and forwarded it to both `OptimizeParlays` and `SelectHighlights`.
- Added `attachDockBoost`, `boostQuerySuffix`, and `boostGoalPtr` in `internal/web/pick_boost.go`; wired boost goal evaluation into `pickPageData`, `pickDock`, `pickTray`, and OOB `pick-dock` updates on `boost_sync=1` in `internal/web/pick.go`.
- Passed active boost goals through `gameHighlightsView`, `slipHighlightsWithBoost`, and `GET /slips/{id}/highlights` in `internal/web/slips.go`, and updated `highlights-strip`, `pick-dock`, and `pick-tray` in `web/templates/partials.html` to include `#pick-state`, render live pass/fail rule chips, boosted return previews, below-floor leg names, and the SGP cushion heads-up note.
- Added `sessionStorage` boost prefill handoff (preserving across Draft commit) and `GET`-only `?book=&boost=` injection for `/slips/{id}/wagers/me` in `web/static/app.js`, and added `wagerViewWithPrefill` in `internal/web/slips.go` so unsaved wagers prefill without overwriting saved wagers.
- Updated `docs/concepts/slips.md` (with `budget.max_lines: 840`) and added `Boost goal` to `GLOSSARY.md`. Added handler and static-asset tests in `internal/web/pick_boost_test.go`. Verified with `good-vibes docs lint` (0 errors), `good-vibes verify lint` (0 issues), and `good-vibes verify test` (PASS).

## Deviations

- Wager prefill lives in `internal/web/slips.go` (`getWager` / `wagerViewWithPrefill`) because this repo has no `internal/web/wagers.go` file.
- Placed `attachDockBoost`, `boostQuerySuffix`, and `boostGoalPtr` in `internal/web/pick_boost.go` alongside Task 3's boost bar helpers.
- Kept the existing `pickDockData(ctx, slip)` signature and added `pickDockDataWithBoost` to avoid churning unrelated callers.
- Removed the now-unused `slipHighlights` wrapper after routing `highlights` through `slipHighlightsWithBoost`.

## Open issues

None.

## Next-phase notes

- All Phase 1 and Phase 2 tasks are complete; ready for final gate and closeout.
