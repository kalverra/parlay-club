## Done

- Added `defaultOptMultiGameMaxPerGame = 1` and `resolveOptimizerMaxPerGame` in `internal/board/optimizer.go` so `OptimizeParlays` defaults `MaxPerGame == 0` to `1` leg per game on multi-game slates (`!opts.SameGameOnly && len(games) > 1`) while disabling the cap on single-game slates and when `SameGameOnly` is true.
- Extracted `runOptimizerSearch` and added a single fallback retry with `maxPerGame = 2` (`defaultOptMaxPerGame`) when the default multi-game cap yields no candidates on a short slate.
- Updated `OptimizeOptions` doc comments to match the new `MaxPerGame` default and fallback behavior.
- Added `TestOptimizeParlaysMultiGameDefaultsCrossGame`, `TestOptimizeParlaysShortSlateFallback` (empty and partial slip), and `TestOptimizeParlaysSingleGameSlate` in `internal/board/optimizer_test.go`.

## Deviations

In addition to falling back when `len(pool) < need`, the retry also triggers when `len(candidates) == 0` under the default multi-game cap. Without that check, short slates with `len(pool) >= need` (for example, 2 games with 3 rows each requesting 4 legs) would pass the pool check and still return empty from DFS.

## Open issues

None.

## Next-phase notes

Phase 3 implements `parlay.EvaluateSGPHaircut`, wires it into `slipHandlers.wagerView`, renders `data-sgp-haircut` in `web/templates/partials.html`, adds handler tests, and updates `docs/reference/odds-math.md`.
