## Done

- Added `board.SuggestionOptions` and `board.Suggestions` in `internal/board/suggestions.go` dispatching to `OptimizeParlays` when `TargetLegs > 0` and to `SelectHighlights` otherwise.
- Added `internal/board/suggestions_test.go` covering auto highlights across risk modes, fit-ranked highlights with `SlipLegs`, same-game highlights, 2–6 leg parlay optimization, and out-of-range `TargetLegs`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can wire `board.Loader` onto `web.Dependencies` and replace the `if targetLegs > 0` branch in `internal/web/slips.go` (`slipHighlights`) and the `SelectHighlights` call in `internal/web/pick.go` (`gameHighlightsView`) with `board.Suggestions`.
