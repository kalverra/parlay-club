# Phase 3: Phase 3: Show SGP payout haircut receipt in My wager

## Done

### Task 4: Add `parlay.EvaluateSGPHaircut` in `internal/parlay` with unit tests, wire it into…

- Added `SGPHaircut` and `EvaluateSGPHaircut` in `internal/parlay/haircut.go` with unit tests in `internal/parlay/haircut_test.go`.
- Refactored `prefillWagerOdds` in `internal/web/slips.go` to share `straightCombinedDecimal`, added `hasSameGameCountingLegs` and `newSGPHaircutView`, and populated `WagerView.SGPHaircut` for saved wagers on slips with 2+ counting legs in one game.
- Rendered the `data-sgp-haircut` callout inside `slip-wager` in `web/templates/partials.html` using existing `warning` and `positive` surface tokens.
- Added `TestMyWagerSGPHaircutReceipt` in `internal/web/wagers_test.go` covering no-boost cuts, empty book prefix, trailing boost, covering boost, under-2% threshold, cross-game slips, and voided duplicate legs.
- Documented `EvaluateSGPHaircut` formulas, threshold, and API row in `docs/reference/odds-math.md`.

## Deviations

### Task 4

Added a `1e-9` float tolerance (`haircutFloatEps`) when comparing `cutPct` against `2.0` so exact 2% cuts like `4.9` vs. `5.0` are not dropped by IEEE 754 rounding (`1.9999999999999907`).

## Open issues

None.

## Next-phase notes

### Task 4

All tasks in the design are complete; ready for final verification and closeout.

## Files touched

- `docs/reference/odds-math.md`
- `internal/parlay/haircut.go`
- `internal/parlay/haircut_test.go`
- `internal/web/slips.go`
- `internal/web/wagers_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: gv-fix 200ms, generate 600ms, mod 0s, lint 14s, test 3.5s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
