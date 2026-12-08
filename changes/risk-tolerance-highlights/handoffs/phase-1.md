# Phase 1: Phase 1: Add risk-tolerance modes to `board.SelectHighlights`

## Done

### Task 1: Add `board.RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and…

- Added `RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and `HighlightOptions.RiskMode` in `internal/board/highlights.go`.
- Implemented Safe mode (prefers `Good Price` with `Hit.Prob >= 0.55`, widens to `>= 0.45` and `Fair Price` fallback, never admits `PriceTagRipOff`, and caps combos at 2 legs), Balanced mode (existing default), and Longshot mode (`Good Price` with `Hit.Prob <= 0.40`, widening to `< 0.50`) across both standalone and `SlipLegs` fit paths.
- Updated `internal/board/highlights_fit_internal_test.go` for the `selectTopFitLegs` signature and added unit and full-slate fit latency tests for all three modes in `internal/board/highlights_test.go`.

## Deviations

### Task 1

- The design referenced `Report.Chance.Prob`; `analyzer.LegReport` exposes this field as `Report.Hit.Prob`, so the implementation uses `Report.Hit.Prob`.

## Open issues

### Task 1

- None.

## Next-phase notes

### Task 1

- Use `board.ParseRiskMode(r.URL.Query().Get("risk"))` in `internal/web/slips.go` and pass `RiskMode` into `board.HighlightOptions` for both slip highlights and game-scoped pick-board highlights.
- `board.RiskBalanced`, `board.RiskSafe`, and `board.RiskLongshot` have string values `"balanced"`, `"safe"`, and `"longshot"`.

## Files touched

- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/eval/eval.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 700ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
