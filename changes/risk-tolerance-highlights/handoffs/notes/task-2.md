# Task 2

## Done

- Extended `HighlightsView` and `GET /slips/{id}/highlights` in `internal/web/slips.go` and `internal/web/pick.go` to parse `?risk=` via `board.ParseRiskMode` and handle optional `&game=` for pick-board game detail highlights.
- Updated `highlights-strip` and `#slip-highlights` in `web/templates/partials.html` with a phone-first **Safe / Balanced / Longshot** segmented toggle, mode-specific subtitles, empty-mode fallback text, and `outerHTML` swap targets that preserve the selected `?risk=` parameter across `board-updated` refreshes.
- Added handler tests `TestSlipHighlightsRiskModes` in `internal/web/slips_test.go` and `TestPickGameHighlightsRiskModeEndpoint` in `internal/web/pick_test.go`.
- Documented the Safe, Balanced, and Longshot highlight modes and `?risk=` endpoint behavior in `docs/concepts/analyzer.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(web): add risk-tolerance toggle to highlights strip

Let viewers switch between Safe, Balanced, and Longshot highlights on open slips and pick-board game detail via a stateless query parameter while keeping the active mode across live board refreshes.
