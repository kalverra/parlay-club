# Phase 3 fix

## Done

- Live Versus standings, ticket headers, and the Live page now build their combined and `Hit` price chances with a zero `HitChance` (price only) when `liveMode` is true; added a live Versus handler test covering all three.
- `HitChanceView` carries whether the chance is implied, and `leg-review-pills` plus `leg-review-inline` print `implied` on raw-price chances so rows using `withoutChance` keep the label; added a raw-price locked-slip row test and updated the research explorer test expectation.
- `TestHideChanceIsListed` now scans templates for `withoutChance` per template block with reasoned entries and rejects stale or unlisted uses.
- Deleted `priceChanceAriaLabel`; `newPriceChanceView`, `pickRowView`, and `buildTrayLegs` now derive their aria labels from `ariaLabel()`.
- Removed dead implied-chance fields and computations from leg, highlight, slip, research, and pricing views, including `slipCombinedOdds`' implied return, `betPriceTexts`' second return, the share reset, and the now-unused `formatImpliedHuman` helper.
- Renamed `task5_display_test.go` to `slip_price_chance_test.go` and `task6_display_test.go` to `research_price_chance_test.go`, dropping the `task5-` fixture ID prefixes.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `TestHideChanceIsListed` now requires a reasoned entry for every template block that calls `withoutChance` as well as every Go function that sets `HideChance` directly.
- `leg-review-pills` and `leg-review-inline` now print `implied` when `HitChance.NoVig` is false; Record Book replay chances should keep setting `NoVig` honestly.
- `task3_display_test.go` remains named after its build task; it was outside this review's requested rename.

## Commit

fix(web): label implied pills and quiet live Versus

Live Versus rows were printing pre-game chances beside the live chance, and rows that hide the price pair's duplicate number lost the only `implied` label. Make live Versus prices price-only, keep the implied label on chance pills, remove the now-dead plain chance fields, and tighten the hide-chance guard.
