## Done

- Removed `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `referenceOdds`, `slip-payout`, and its `render.go`, `share.go`, and `slip.html` references.
- Added `HasCombinedOdds`, `CombinedOdds`, `CombinedDecimal`, and `CombinedImplied` to `SlipView` and populated them in `buildSlipPage` via `slipCombinedOdds` using `parlay.CombinedOdds`, `parlay.DecimalToAmerican`, `parlay.DecimalImpliedProb`, and `parlay.FormatChance`.
- Rendered combined American odds inline in the `slip-panel` headers and updated `slip-share-view` to read the new `SlipView` fields.
- Updated `internal/web/slips_test.go`, `internal/web/slips_unit_test.go`, `internal/web/help_bubble_test.go`, and `docs/reference/routes.md` to reflect the retired payout route and inline combined odds.

## Deviations

- Computed combined odds in `buildSlipPage` (called by `slipPageData`, `shareCardData`, `renderPanel`, and `slipView`) instead of only `slipView`, so HTMX panel refreshes and `/s/{token}` share views also receive `HasCombinedOdds` and friends without extra queries.
- Used `parlay.CombinedOdds` and `parlay.DecimalImpliedProb` (the actual `internal/parlay` symbols, rather than the design's `parlay.Combine` / `parlay.ImpliedProb` shorthand) and omitted the `"implied"` title attribute when `LiveMode` or `Live.Show` is active so live and settled views stay free of pre-game implied-chance text.

## Open issues

- `docs/concepts/slips.md` still references the retired payout calculator; Phase 2 and Phase 3 already own updating `docs/concepts/slips.md`.

## Next-phase notes

- `slip-panel` currently renders `[data-slip-combined-odds]` in the header paragraph; Phase 3 will relocate it into the unified locked card's summary strip beside Parlay grade and Sweat pacing.

## Commit

refactor(web): inline combined odds, drop payout

The standalone payout calculator added vertical clutter on mobile and duplicated odds math already handled by the wager flow. Surfacing combined odds directly on SlipView keeps the key number visible in the slip header while preparing for the wager modal and unified locked card.
