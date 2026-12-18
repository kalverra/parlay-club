## Done

- Added `hasEligibleWindowOutsideEarly(games map[string]Game) bool` in `internal/analyzer/pacing.go` (skipping zero kickoffs) and passed it into `pacingNote(groups, hasNonEarlyEligible)`.
- Gated `"All eggs in the 1 PM basket. Done by 4:30."` on `hasNonEarlyEligible` so Early-only slips stay quiet while multi-window slates still show the note.
- Updated `TestPacingNotes` in `internal/analyzer/parlay_test.go` to cover both an Early-only slip (empty note) and a multi-window slate (note shown), and updated `TestPacingCopyNeverLectures` in `internal/analyzer/parlay_internal_test.go` for the new `pacingNote` signature.
- Updated `## Sweat pacing` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the multi-window requirement.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can proceed with recalibrating `pass_vs_rush`, `trailing_rb`, `dog_spread_fav_ml` / `dog_spread_fav_ml_middle`, `blowout_passing`, and `fav_rb_td` across `internal/analyzer/rules.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`, and updating affected fixtures in `internal/analyzer`, `internal/board/highlights_test.go`, `internal/web/analyzer_test.go`, and `internal/web/pick_test.go`.
