## Done

- Updated `oneGamePile` in `internal/analyzer/lint.go` to return `nil` when `len(c.games) <= 1` and to title multi-game pile findings `"Everything in one game"` when `len(group) == len(c.legs)` or `"Heavy on one game"` otherwise.
- Added `legGame map[int64]string` on `lintContext` and moved `lintSameGameNote` out of `finding` into `finish`, appending the note once per game to the first sorted Green same-game finding.
- Updated `lintOneGamePile` in `internal/analyzer/catalog.go`, expanded `internal/analyzer/lint_test.go` for 1-game, all-in, and heavy pile titles plus per-game Green note deduplication, and checked both title variants in `internal/analyzer/lint_copy_test.go`.
- Added a second scheduled game to `TestHelpBubblesTargetExistingDocsAnchors` in `internal/web/help_bubble_test.go` so the three legs in game 1 still trigger `one_game_pile` on a multi-game slate and render a `#lint-` help bubble.
- Updated `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md` to match the new `one_game_pile` scope and per-game same-game note behavior.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 can update `internal/analyzer/pacing.go` using the same `games` map scope pattern, plus `internal/analyzer/parlay_test.go`, `internal/analyzer/parlay_internal_test.go`, and the `## Sweat pacing` sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.
