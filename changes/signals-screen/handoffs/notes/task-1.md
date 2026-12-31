## Done

- Added `analyzer.MarketRead` and `analyzer.ReadMarket` in `internal/analyzer/value.go`, reporting books, whether a comparison exists, signed points versus the median, and hold in percentage points.
- Routed `priceVsMarketRows` and `priceThinRow` through `ReadMarket`, so the `Price vs. market` row and the exported read share one comparison.
- Added table tests in `internal/analyzer/value_test.go` for better, even, and worse prices, too few books, unknown hold (confirming it never uses the baseline estimate), no quote, and missing odds, each checked against the `Price vs. market` row.

## Deviations

- `Compared` is also false when odds are missing or invalid even with three or more books. That preserves the old nil-row behavior, while `Books` still reports the quote's count. The design only called out the under-`valueMinBooks` case.
- `HoldPct` is in percentage points (`4.5` for 4.5%), per the design's comment, and is converted from `MarketQuote.HoldPct` inside `ReadMarket`.

## Open issues

None.

## Next-phase notes

- `MarketRead.HoldPct` is already in percentage points, so the Signals wording can format it directly with `%.1f%%`.
- `priceThinRow` now takes just the book count; its copy is unchanged.

## Commit

feat(analyzer): expose market read helper

The Signals screen needs to word Good Price reasons from the same comparison the Price vs. market row uses, so both now read one shared helper.
