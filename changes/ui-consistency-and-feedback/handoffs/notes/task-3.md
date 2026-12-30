# Task 3: Unify price and Hit chance rendering

## Done

- Added a shared `hit-chance-pill` partial (`ui-badge ui-badge--pill chance-*`) and routed `leg-review-inline`, `leg-review-pills`, pick cells, Market Table prop buttons, BestFits cards, and secondary-book prop rows through it.
- Updated `pick-market-btn-body` to render the band-tinted chance pill beside the shared `.ui-odds` badge, while `BestFitCardView`/`FeaturedFitCardView` now carry `Review` and render the same pill + `.ui-odds` pair.
- Updated split-line secondary-book rows (`split-line-subtle`) to echo the primary button with chance pill then mono `.ui-odds` price, while keeping the compact `split-line-badge` markup intact for the page-size budget.
- Kept the 12px mono chance floor by moving `font-mono`/`tabular-nums` typography onto the shared `.chance-*` rules.
- Updated pick, featured-shelf, and price-guard tests to assert the unified pill and odds markup and to allowlist the new hidden-chance view builders.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `SplitLineItem` now carries `RowPriceChance` (price-only `.ui-odds`) and `Review` in addition to the full `PriceChance` used by `split-line-badge`; keep both fields when touching split-line rendering.
- BestFits cards still use `.ui-card`; migrate them onto `.ui-ticket-card` in the next task, preserving the `Review`-driven chance pill and `.ui-odds` price.
- The pick-board game-shelf page-size test is close to its 150 KB ceiling, so avoid expanding repeated per-row markup without trimming elsewhere.

## Commit

feat(web): unify price and hit chance markup

Pick detail, featured fits, and secondary book rows each rendered odds and Hit chance with different weight and color. One pill-and-badge grammar makes the chance feel consistent wherever a price appears.
