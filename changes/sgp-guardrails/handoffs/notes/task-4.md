## Done

- Added `SGPHaircut` and `EvaluateSGPHaircut` in `internal/parlay/haircut.go` with unit tests in `internal/parlay/haircut_test.go`.
- Refactored `prefillWagerOdds` in `internal/web/slips.go` to share `straightCombinedDecimal`, added `hasSameGameCountingLegs` and `newSGPHaircutView`, and populated `WagerView.SGPHaircut` for saved wagers on slips with 2+ counting legs in one game.
- Rendered the `data-sgp-haircut` callout inside `slip-wager` in `web/templates/partials.html` using existing `warning` and `positive` surface tokens.
- Added `TestMyWagerSGPHaircutReceipt` in `internal/web/wagers_test.go` covering no-boost cuts, empty book prefix, trailing boost, covering boost, under-2% threshold, cross-game slips, and voided duplicate legs.
- Documented `EvaluateSGPHaircut` formulas, threshold, and API row in `docs/reference/odds-math.md`.

## Deviations

Added a `1e-9` float tolerance (`haircutFloatEps`) when comparing `cutPct` against `2.0` so exact 2% cuts like `4.9` vs. `5.0` are not dropped by IEEE 754 rounding (`1.9999999999999907`).

## Open issues

None.

## Next-phase notes

All tasks in the design are complete; ready for final verification and closeout.
