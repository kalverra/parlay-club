# Phase 1: Phase 1: Scope-aware crowding, SGP note dedup, and sweat pacing

## Done

### Task 1: Make `one_game_pile` skip 1-game `games` maps and distinguish…

- Updated `oneGamePile` in `internal/analyzer/lint.go` to return `nil` when `len(c.games) <= 1` and to title multi-game pile findings `"Everything in one game"` when `len(group) == len(c.legs)` or `"Heavy on one game"` otherwise.
- Added `legGame map[int64]string` on `lintContext` and moved `lintSameGameNote` out of `finding` into `finish`, appending the note once per game to the first sorted Green same-game finding.
- Updated `lintOneGamePile` in `internal/analyzer/catalog.go`, expanded `internal/analyzer/lint_test.go` for 1-game, all-in, and heavy pile titles plus per-game Green note deduplication, and checked both title variants in `internal/analyzer/lint_copy_test.go`.
- Added a second scheduled game to `TestHelpBubblesTargetExistingDocsAnchors` in `internal/web/help_bubble_test.go` so the three legs in game 1 still trigger `one_game_pile` on a multi-game slate and render a `#lint-` help bubble.
- Updated `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md` to match the new `one_game_pile` scope and per-game same-game note behavior.

### Task 2: Suppress `"All eggs in the 1 PM basket. Done by 4:30."` in…

- Added `hasEligibleWindowOutsideEarly(games map[string]Game) bool` in `internal/analyzer/pacing.go` (skipping zero kickoffs) and passed it into `pacingNote(groups, hasNonEarlyEligible)`.
- Gated `"All eggs in the 1 PM basket. Done by 4:30."` on `hasNonEarlyEligible` so Early-only slips stay quiet while multi-window slates still show the note.
- Updated `TestPacingNotes` in `internal/analyzer/parlay_test.go` to cover both an Early-only slip (empty note) and a multi-window slate (note shown), and updated `TestPacingCopyNeverLectures` in `internal/analyzer/parlay_internal_test.go` for the new `pacingNote` signature.
- Updated `## Sweat pacing` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the multi-window requirement.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 can update `internal/analyzer/pacing.go` using the same `games` map scope pattern, plus `internal/analyzer/parlay_test.go`, `internal/analyzer/parlay_internal_test.go`, and the `## Sweat pacing` sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Task 2

Phase 2 can proceed with recalibrating `pass_vs_rush`, `trailing_rb`, `dog_spread_fav_ml` / `dog_spread_fav_ml_middle`, `blowout_passing`, and `fav_rb_td` across `internal/analyzer/rules.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`, and updating affected fixtures in `internal/analyzer`, `internal/board/highlights_test.go`, `internal/web/analyzer_test.go`, and `internal/web/pick_test.go`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/catalog.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/pacing.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/web/help_bubble_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/reference/analyzer-rules.md, generate 600ms, lint changed: internal/analyzer/pacing.go, test 8.7s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
