# Phase 2: Phase 2: Default multi-game highlights and optimizer to cross-game builds

## Done

### Task 2: Update `internal/board/highlights.go` (`selectTopFitLegs`, `selectTopParlays`) so…

- Added `multiGame := !opts.SameGameOnly && len(games) > 1` in `internal/board/highlights.go` and passed it to `selectTopFitLegs` and `selectTopParlays`.
- Updated `selectTopFitLegs` and `compareFitLegs` so multi-game slates track `sameGame`, rank cross-game legs ahead of same-game legs without promoting Green stacks or overwriting their price reason, and keep Green-first ranking on single-game slates and `SameGameOnly`.
- Updated `collectAParlayCandidates` and `validCombo` so multi-game Auto combos stay cross-game (one leg per game).
- Updated `internal/board/highlights_fit_internal_test.go` and `internal/board/highlights_test.go` to cover multi-game cross-game fit ordering, `SameGameOnly` Green-stack promotion, Safe-mode fit ranking, and cross-game Auto combos.
- Updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md` to document the multi-game cross-game highlight defaults, trimming `analyzer.md` back within its 305-line budget.

### Task 3: Update `internal/board/optimizer.go` (`OptimizeParlays`) to default multi-game builds…

- Added `defaultOptMultiGameMaxPerGame = 1` and `resolveOptimizerMaxPerGame` in `internal/board/optimizer.go` so `OptimizeParlays` defaults `MaxPerGame == 0` to `1` leg per game on multi-game slates (`!opts.SameGameOnly && len(games) > 1`) while disabling the cap on single-game slates and when `SameGameOnly` is true.
- Extracted `runOptimizerSearch` and added a single fallback retry with `maxPerGame = 2` (`defaultOptMaxPerGame`) when the default multi-game cap yields no candidates on a short slate.
- Updated `OptimizeOptions` doc comments to match the new `MaxPerGame` default and fallback behavior.
- Added `TestOptimizeParlaysMultiGameDefaultsCrossGame`, `TestOptimizeParlaysShortSlateFallback` (empty and partial slip), and `TestOptimizeParlaysSingleGameSlate` in `internal/board/optimizer_test.go`.

## Deviations

### Task 3

In addition to falling back when `len(pool) < need`, the retry also triggers when `len(candidates) == 0` under the default multi-game cap. Without that check, short slates with `len(pool) >= need` (for example, 2 games with 3 rows each requesting 4 legs) would pass the pool check and still return empty from DFS.

## Open issues

None.

## Next-phase notes

### Task 2

Next task updates `internal/board/optimizer.go` (`OptimizeParlays`) to default multi-game builds to 1 leg per game with fallback to 2 on short slates.

### Task 3

Phase 3 implements `parlay.EvaluateSGPHaircut`, wires it into `slipHandlers.wagerView`, renders `data-sgp-haircut` in `web/templates/partials.html`, adds handler tests, and updates `docs/reference/odds-math.md`.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: generate 400ms, mod 0s, lint 9.2s, test 2.6s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
