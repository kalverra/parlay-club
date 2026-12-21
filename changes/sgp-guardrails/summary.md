---
slug: sgp-guardrails
run: 20261221-192556-sgp-guardrails
outcome: done
generated: 2026-12-21T19:36:56Z
---

# Run summary: sgp-guardrails

## Outcome

- Status: done
- Branch: sgp-guardrails
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 5
- Duration: 10m10s
- Cost: $—
- Fresh input tokens: 767560
- Cache read tokens: 5115248
- Cache write tokens: 0
- Output tokens: 74061

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 3866740 | $— |
| gemini-4-neon-medium | 2090129 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 5m40s | 56% |
| Gate checks | 1m4s | 11% |
| Review | 1m51s | 18% |
| Other | 1m35s | 16% |

## Phases

### Phase 1: Add Yellow same-game parlay linter rule and catalog entry

Tasks:

- [x] Add `same_game_parlay` (`LintYellow`) to `internal/analyzer/lint.go` for games with exactly 2 legs on multi-game slates (`len(c.games) > 1`), register it in `internal/analyzer/catalog.go`, add unit and copy tests in `lint_test.go` and `lint_copy_test.go`, and update `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

Phase totals: 1 checkpoints, 1m4s, $—, 531554 input / 7049 output / 453505 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `same_game_parlay` (`LintYellow`) to `internal/analyzer/lint.go` for games with…

- Added `same_game_parlay` (`LintYellow`) in `internal/analyzer/lint.go` for games with exactly 2 legs on multi-game slates (`len(c.games) > 1`), handing off to `one_game_pile` at 3+ legs and staying quiet on single-game slates.
- Registered `lintSameGameParlay` in `internal/analyzer/catalog.go` (`Catalog()`) with anchor `lint-same_game_parlay`.
- Added unit tests in `internal/analyzer/lint_test.go` covering multi-game 2-leg SGP (including mixed owners and unchanged Parlay grade), 3-leg handoff to `one_game_pile`, 1-game slate quietness, and `Catalog()` registration.
- Added `same_game_parlay` to the copy check in `internal/analyzer/lint_copy_test.go` (`kc-lv` in the fixture already had 2 legs).
- Documented `same_game_parlay` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Phase 2: Default multi-game highlights and optimizer to cross-game builds

Tasks:

- [x] Update `internal/board/highlights.go` (`selectTopFitLegs`, `selectTopParlays`) so multi-game slates rank cross-game `Good Price` fits ahead of same-game legs and keep Auto combos cross-game while preserving Green fits on single-game slates and `#pick-detail`, with tests and doc updates in `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.
- [x] Update `internal/board/optimizer.go` (`OptimizeParlays`) to default multi-game builds to `1` leg per game (with fallback to `2` when `TargetLegs` exceeds eligible game count), with unit tests covering multi-game, short-slate, and single-game builds.

Phase totals: 2 checkpoints, 2m28s, $—, 1176818 input / 23659 output / 1028555 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Show SGP payout haircut receipt in My wager

Tasks:

- [x] Add `parlay.EvaluateSGPHaircut` in `internal/parlay` with unit tests, wire it into `slipHandlers.wagerView` using shared straight combined odds for slips with 2+ counting legs in one game, render the `data-sgp-haircut` callout in `web/templates/partials.html`, add handler tests in `internal/web/wagers_test.go`, and document the formula in `docs/reference/odds-math.md`.

Phase totals: 2 checkpoints, 6m15s, $—, 4024462 input / 40749 output / 3518502 cache read / 0 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `parlay.EvaluateSGPHaircut` in `internal/parlay` with unit tests, wire it into…

- Added `SGPHaircut` and `EvaluateSGPHaircut` in `internal/parlay/haircut.go` with unit tests in `internal/parlay/haircut_test.go`.
- Refactored `prefillWagerOdds` in `internal/web/slips.go` to share `straightCombinedDecimal`, added `hasSameGameCountingLegs` and `newSGPHaircutView`, and populated `WagerView.SGPHaircut` for saved wagers on slips with 2+ counting legs in one game.
- Rendered the `data-sgp-haircut` callout inside `slip-wager` in `web/templates/partials.html` using existing `warning` and `positive` surface tokens.
- Added `TestMyWagerSGPHaircutReceipt` in `internal/web/wagers_test.go` covering no-boost cuts, empty book prefix, trailing boost, covering boost, under-2% threshold, cross-game slips, and voided duplicate legs.
- Documented `EvaluateSGPHaircut` formulas, threshold, and API row in `docs/reference/odds-math.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
