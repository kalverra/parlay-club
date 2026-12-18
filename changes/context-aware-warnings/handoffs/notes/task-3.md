## Done

- Recalibrated linter thresholds in `internal/analyzer/rules.go`: raised `blowoutSpread` to `-9.5`, added `trailingML = 175`, `middleSpreadMax = 3.5`, `clearFavSpread = -2.5`, and `clearFavML = -140`, updated `trailingUnderdog` to require `+4.5` spread or `+175` ML, and added `clearFavorite`.
- Updated `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`: downgraded `pass_vs_rush` from Red to Yellow with busy-offense copy, split `dog_spread_fav_ml` at `+3.5` into Red `dog_spread_fav_ml` and Yellow `dog_spread_fav_ml_middle` (`"Threading the middle"`), and switched `fav_rb_td` to `clearFavorite`.
- Updated tests across `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `internal/board/highlights_test.go`, `internal/board/highlights_fit_internal_test.go`, `internal/web/analyzer_test.go`, `internal/web/pick_test.go`, and `internal/web/slips_test.go` (covering threshold boundaries, zero Parlay grade penalty for Yellow findings, Red `blowout_passing` fit-ranking fixtures, `-10.5` blowout fixtures, and `pass_vs_rush` no longer blocking highlights combos/fits).
- Updated the Construction linter tables and highlights note in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same game-total `UNDER` leg inside `internal/analyzer/lint.go` and add overlap/standalone tests in `internal/analyzer/lint_test.go` and `internal/analyzer/parlay_test.go`.
