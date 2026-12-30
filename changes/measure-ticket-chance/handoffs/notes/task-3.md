# Task 3 note

## Done

- Added `internal/eval/clustered.go` with the additive `sums [6]float64` type and leave-one-game-out jackknife `clusteredError`, sorting game IDs for deterministic arithmetic and returning `ok=false` below the minimum or when any leave-one-out stat is undefined.
- Added `DefaultMinPairGames = 20` in `internal/eval/types.go`.
- Added `clusteredErrorWithMin` so fixtures can lower the minimum game count without changing the production signature.
- Added `internal/eval/clustered_internal_test.go` covering the hand-worked three-game case (SE 1/3), the minimum-games boundary, an undefined leave-one-out, and doubled pairs inside each game leaving the error unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `clusteredError` treats `len(byGame)` as the game count, so callers should put only games that contributed observations in the map and add each cross-game observation to every game it touches.
- Use `clusteredErrorWithMin` in fixtures that need fewer than 20 games; production callers should use `clusteredError` with `DefaultMinPairGames`.
- The existing `z95` constant in `pairs.go` is ready for the `±z95 * se` intervals.

## Commit

feat(eval): add clustered jackknife error

Pair and ticket estimates need intervals that respect games sharing outcomes. A leave-one-game-out jackknife gives later estimates a clustered standard error instead of treating every observation as independent.
