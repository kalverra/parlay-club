# Task 7

## Done

- Added `MinHitPct` and `MaxHitPct` bounds filtering to `board.SuggestionOptions`, `board.HighlightOptions`, and `board.OptimizeOptions`, plus exported `board.RowHitPct` (preferring fair probability, falling back to implied odds, rejecting unpriced `OTHER` rows).
- Scoped `internal/web/pick.go` (`pickPageData`, `pickDetailData`, `dockFrom`, `pickPairRow`) and `internal/web/slips.go` (`highlights`, `slipHighlights`) strictly to `slips.VisibleLegsForViewer` so pre-reveal Versus picks never leak through combo warnings, Best Fits, Cleanest Builds, tray, or dock analyzer reviews.
- Added the Versus rules bar on `web/templates/pick.html`, `Outside rules` muted disabled buttons for out-of-range `per_leg` options, and the `?eligible=1` `"Hide ineligible"` toggle chip in `pick-detail`.
- Added `VersusTicketChanceView` to `PickDockView` and rendered live ticket Hit chance target indicators in both `pick-dock` and `pick-tray` for `ticket` rules, plus `"Ready up · Back to slip"` dock action copy for `slips.StepReady`.
- Added unit and handler privacy tests in `internal/board/versus_test.go` and `internal/web/pick_versus_test.go`.

## Deviations

- Defaulted the `"Hide ineligible"` filter (`?eligible=1`) to off on server render so zero-JS visitors and tests see muted `Outside rules` options with an explicit toggle chip to hide them.

## Open issues

None.

## Next-phase notes

- Phase 4 can reuse `slips.VisibleLegsForViewer` and `slips.VersusRuleSummary` for the Versus lobby, activity feed filtering, and pre-reveal `/s/{token}` redaction.

## Commit

feat(pick): scope Versus board and add rule UX

Keep unrevealed opponent picks out of pick-board signals, highlights, tray, and dock views, and surface Versus per-leg eligibility and ticket Hit chance targets while picking.
