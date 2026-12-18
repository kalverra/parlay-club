# Phase 2: Phase 2: Recalibrate existing rules and fold stacked Under conflicts

## Done

### Task 3: Downgrade `pass_vs_rush` to Yellow, tighten `trailing_rb` (ML `>= +175`), split…

- Recalibrated linter thresholds in `internal/analyzer/rules.go`: raised `blowoutSpread` to `-9.5`, added `trailingML = 175`, `middleSpreadMax = 3.5`, `clearFavSpread = -2.5`, and `clearFavML = -140`, updated `trailingUnderdog` to require `+4.5` spread or `+175` ML, and added `clearFavorite`.
- Updated `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`: downgraded `pass_vs_rush` from Red to Yellow with busy-offense copy, split `dog_spread_fav_ml` at `+3.5` into Red `dog_spread_fav_ml` and Yellow `dog_spread_fav_ml_middle` (`"Threading the middle"`), and switched `fav_rb_td` to `clearFavorite`.
- Updated tests across `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `internal/board/highlights_test.go`, `internal/board/highlights_fit_internal_test.go`, `internal/web/analyzer_test.go`, `internal/web/pick_test.go`, and `internal/web/slips_test.go` (covering threshold boundaries, zero Parlay grade penalty for Yellow findings, Red `blowout_passing` fit-ranking fixtures, `-10.5` blowout fixtures, and `pass_vs_rush` no longer blocking highlights combos/fits).
- Updated the Construction linter tables and highlights note in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Task 4: Fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same…

- Added `foldedUnderIDs` on `lintContext` and `isFavRunawaySpread` in `internal/analyzer/lint.go`, running `totalContradiction()` before `favSpreadUnder()` so any same-game favorite spread at `-6.5` or shorter folds into `total_contradiction` and suppresses the duplicate `fav_spread_under` banner on that `UNDER`.
- Updated `internal/analyzer/lint_copy_test.go` (`lintCopyFixture`) with a third game (`kc-lv`: `KC -7.5` + `Under 41.5`) so the fixture still exercises both `total_contradiction` and standalone `fav_spread_under`.
- Added overlap and separate-game standalone tests in `internal/analyzer/lint_test.go` and a `-8` single-charge Parlay grade test in `internal/analyzer/parlay_test.go`.
- Updated `fav_spread_under` and `total_contradiction` rows in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same game-total `UNDER` leg inside `internal/analyzer/lint.go` and add overlap/standalone tests in `internal/analyzer/lint_test.go` and `internal/analyzer/parlay_test.go`.

### Task 4

Phase 3 can now add `total_over_contradiction`, `receiver_cluster`, `quiet_game_stack`, and `dog_passing_stack` in `internal/analyzer/correlation.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/catalog.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/analyzer/rules.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/web/analyzer_test.go`
- `internal/web/pick_test.go`
- `internal/web/slips_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 200ms, generate 500ms, lint 11.3s, test 3.2s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
