## Done

- Added `multiGame := !opts.SameGameOnly && len(games) > 1` in `internal/board/highlights.go` and passed it to `selectTopFitLegs` and `selectTopParlays`.
- Updated `selectTopFitLegs` and `compareFitLegs` so multi-game slates track `sameGame`, rank cross-game legs ahead of same-game legs without promoting Green stacks or overwriting their price reason, and keep Green-first ranking on single-game slates and `SameGameOnly`.
- Updated `collectAParlayCandidates` and `validCombo` so multi-game Auto combos stay cross-game (one leg per game).
- Updated `internal/board/highlights_fit_internal_test.go` and `internal/board/highlights_test.go` to cover multi-game cross-game fit ordering, `SameGameOnly` Green-stack promotion, Safe-mode fit ranking, and cross-game Auto combos.
- Updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md` to document the multi-game cross-game highlight defaults, trimming `analyzer.md` back within its 305-line budget.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Next task updates `internal/board/optimizer.go` (`OptimizeParlays`) to default multi-game builds to 1 leg per game with fallback to 2 on short slates.
