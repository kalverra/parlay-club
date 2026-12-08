# Task 1 Notes

## Done

- Added `RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and `HighlightOptions.RiskMode` in `internal/board/highlights.go`.
- Implemented Safe mode (prefers `Good Price` with `Hit.Prob >= 0.55`, widens to `>= 0.45` and `Fair Price` fallback, never admits `PriceTagRipOff`, and caps combos at 2 legs), Balanced mode (existing default), and Longshot mode (`Good Price` with `Hit.Prob <= 0.40`, widening to `< 0.50`) across both standalone and `SlipLegs` fit paths.
- Updated `internal/board/highlights_fit_internal_test.go` for the `selectTopFitLegs` signature and added unit and full-slate fit latency tests for all three modes in `internal/board/highlights_test.go`.

## Deviations

- The design referenced `Report.Chance.Prob`; `analyzer.LegReport` exposes this field as `Report.Hit.Prob`, so the implementation uses `Report.Hit.Prob`.

## Open issues

- None.

## Next-phase notes

- Use `board.ParseRiskMode(r.URL.Query().Get("risk"))` in `internal/web/slips.go` and pass `RiskMode` into `board.HighlightOptions` for both slip highlights and game-scoped pick-board highlights.
- `board.RiskBalanced`, `board.RiskSafe`, and `board.RiskLongshot` have string values `"balanced"`, `"safe"`, and `"longshot"`.

## Commit

feat(board): add risk-tolerance modes to SelectHighlights

Support Safe, Balanced, and Longshot highlight selection so groups can tune Cleanest builds recommendations toward higher hit chance or longer payouts without altering analyzer grading rules or adding persistent state.
