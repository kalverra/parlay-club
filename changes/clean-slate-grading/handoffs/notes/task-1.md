# Task 1 handoff

## Done

- Added `MarketQuote` and `BuildMarketQuotes`, keyed like `SharpLineKey`, with median raw implied price, median two-way
  hold, and book count across traditional books.
- Added `Game.Quotes` and `Game.Kickoff`, filled by `GameFromDB`, `LoadSlipSignals`, `LoadBoardSignals`, and the eval
  replay loader.
- Added `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, `GradeLeg`, and `ValueGrade.Facts()` with the chalk,
  hold, key-number, and price-vs-market rows, the verdict table, and the letter bands.
- Added table tests and property tests for the value table, hit bands, no-win-probability behavior, the sum invariant,
  facts ordering, and the copy guard.
- Added the glossary terms Hit chance and Value grade.

## Deviations

- `MarketQuote` is built by a sibling `BuildMarketQuotes` function instead of adding a second return value to
  `BuildSharpLineBenchmarks`. That keeps every existing sharp-benchmark caller and test unchanged.
- Fixed a pre-existing time-dependent web test: `newSlipFixtureAt` built the slip service with a nil clock, so after
  Nov 29 2026 the service saw the real date and skipped the slate-scope check. The fixture now passes its clock to
  `slips.New`.
- Corrected the design's worst-case arithmetic from 26 to 16. All four negative factors stack to 16, which is still
  positive, so no clamp row is needed.

## Open issues

- `PayoutShare` stays zero until the slip-level review exists; `GradeLeg` has no ticket to divide by.
- Value grades require `hasGame`; a priced leg with no game gets a hit chance only.
- A caller that builds `analyzer.Game` by hand must attach `Quotes` for hold and price rows to use measured market data.
  Without them the baseline hold and `price_thin` rows still render.
- The no-win-probability property is covered for value scores only. Hit chance intentionally tracks price.

## Next-phase notes

- The Parlay grade can reuse `Explanation` and the same `90 + Σ Impact` shape, but its rows start from the leg average
  rather than the value base.
- `HitChance` is already banded and tinted from the fair reference: the leg surfaces can map `Band` to `--chance-1`
  through `--chance-4` without recomputing probability.
- `Game.Kickoff` is populated for both live signals and replay, so pacing can read it directly.

## Commit

Add market quotes and value grades to the analyzer

The clean-slate engine needs the price people can actually get, not just the de-vigged fair number, so legs can be
graded on hold, chalk, key numbers, and price against the median. This lands those primitives beside the old engine and
adds kickoff plus the two glossary terms the new surfaces use.
