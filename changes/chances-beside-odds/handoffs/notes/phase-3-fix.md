# Phase 3 fix

## Done

- Live Versus standings, ticket headers, and the Live page now build their combined and `Hit` price chances with a zero `HitChance` (price only) when `liveMode` is true; added a live Versus handler test covering all three.
- `HitChanceView` carries whether the chance is implied, and `leg-review-pills`, `leg-review-inline`, and `pick-market-btn-body` print `implied` on raw-price chances; added raw-price locked-slip and market-button tests and updated the research explorer expectation.
- `TestHideChanceIsListed` now scans templates for `withoutChance` per template block with reasoned entries and rejects stale or unlisted uses.
- Deleted `priceChanceAriaLabel`; `newPriceChanceView`, `pickRowView`, and `buildTrayLegs` derive their aria labels from `ariaLabel()`, and renamed the task5/task6 display tests by behavior.
- Removed dead chance and pricing text fields from leg, highlight, slip, research, and pricing views, along with `slipCombinedOdds`' implied return, `betPriceTexts`, `formatImpliedHuman`, `OddsText`, `HomePrice`, `ConsensusPrice`, `BestPrice`, and `BetBookView.Price`.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `TestHideChanceIsListed` requires a reasoned entry for every template block that calls `withoutChance` as well as every Go function that sets `HideChance` directly.
- `leg-review-pills`, `leg-review-inline`, and `pick-market-btn-body` label raw-price chances `implied`; Record Book replay chances should keep setting `NoVig` honestly.
- `task3_display_test.go` remains named after its build task; it was outside this review's requested rename.

## Commit

fix(web): label price pills and drop dead odds

Pick market buttons printed a bare raw-price percent beside a hidden-chance price pair, and research pricing views still computed unused price strings. Label raw-price market pills `implied` and remove the dead pricing fields and helpers.
