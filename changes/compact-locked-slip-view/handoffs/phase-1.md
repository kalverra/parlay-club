# Phase 1: Phase 1: Retire the Payout calculator and add inline combined odds

## Done

### Task 1: Remove `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `slip-payout`, and its…

- Removed `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `referenceOdds`, `slip-payout`, and its `render.go`, `share.go`, and `slip.html` references.
- Added `HasCombinedOdds`, `CombinedOdds`, `CombinedDecimal`, and `CombinedImplied` to `SlipView` and populated them in `buildSlipPage` via `slipCombinedOdds` using `parlay.CombinedOdds`, `parlay.DecimalToAmerican`, `parlay.DecimalImpliedProb`, and `parlay.FormatChance`.
- Rendered combined American odds inline in the `slip-panel` headers and updated `slip-share-view` to read the new `SlipView` fields.
- Updated `internal/web/slips_test.go`, `internal/web/slips_unit_test.go`, `internal/web/help_bubble_test.go`, and `docs/reference/routes.md` to reflect the retired payout route and inline combined odds.

## Deviations

### Task 1

- Computed combined odds in `buildSlipPage` (called by `slipPageData`, `shareCardData`, `renderPanel`, and `slipView`) instead of only `slipView`, so HTMX panel refreshes and `/s/{token}` share views also receive `HasCombinedOdds` and friends without extra queries.
- Used `parlay.CombinedOdds` and `parlay.DecimalImpliedProb` (the actual `internal/parlay` symbols, rather than the design's `parlay.Combine` / `parlay.ImpliedProb` shorthand) and omitted the `"implied"` title attribute when `LiveMode` or `Live.Show` is active so live and settled views stay free of pre-game implied-chance text.

## Open issues

### Task 1

- `docs/concepts/slips.md` still references the retired payout calculator; Phase 2 and Phase 3 already own updating `docs/concepts/slips.md`.

## Next-phase notes

### Task 1

- `slip-panel` currently renders `[data-slip-combined-odds]` in the header paragraph; Phase 3 will relocate it into the unified locked card's summary strip beside Parlay grade and Sweat pacing.

## Files touched

- `docs/reference/routes.md`
- `internal/web/help_bubble_test.go`
- `internal/web/render.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `web/templates/partials.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate reused, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
