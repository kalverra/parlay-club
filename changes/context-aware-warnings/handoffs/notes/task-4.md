## Done

- Added `foldedUnderIDs` on `lintContext` and `isFavRunawaySpread` in `internal/analyzer/lint.go`, running `totalContradiction()` before `favSpreadUnder()` so any same-game favorite spread at `-6.5` or shorter folds into `total_contradiction` and suppresses the duplicate `fav_spread_under` banner on that `UNDER`.
- Updated `internal/analyzer/lint_copy_test.go` (`lintCopyFixture`) with a third game (`kc-lv`: `KC -7.5` + `Under 41.5`) so the fixture still exercises both `total_contradiction` and standalone `fav_spread_under`.
- Added overlap and separate-game standalone tests in `internal/analyzer/lint_test.go` and a `-8` single-charge Parlay grade test in `internal/analyzer/parlay_test.go`.
- Updated `fav_spread_under` and `total_contradiction` rows in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can now add `total_over_contradiction`, `receiver_cluster`, `quiet_game_stack`, and `dog_passing_stack` in `internal/analyzer/correlation.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`.
