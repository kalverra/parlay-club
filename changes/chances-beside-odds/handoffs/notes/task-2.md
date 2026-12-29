# Task 2 handoff

## Done

- Deleted `betDevigEdge` and its spread/opposite-selection helpers, and read the research bet page's edge from the bet's `HitChance.Prob` minus the best cached price's implied chance, shown only when `ComputeEV`'s real-market-reference test passes.
- Added `analyzer.HitChanceFromPrice` for a raw book price's break-even implied chance and routed the bet page edge through it; `BuildPricing` now takes the bet's `HitChance` and market-reference flag instead of re-de-vigging.
- Added `TestOnlyTheAnalyzerTurnsPricesIntoChances`, scanning non-test Go files for de-vig calls outside `internal/analyzer` and raw implied-probability calls outside `internal/analyzer`, `internal/parlay`, and a reasoned allowlist.
- Added pricing tests for sharp, consensus, same-book two-way, mismatched spread lines, one-way quotes, and one-way touchdown estimates, plus a `LoadBet` check that the edge matches the shown Hit chance.
- Updated `docs/concepts/analyzer.md` and `docs/reference/odds-math.md` to describe the single seam and the bet page edge.

## Deviations

- The design named the three widened analyzer methods but not a raw-price helper; added `HitChanceFromPrice` because the guard requires break-even chances for a single book's price to come from an analyzer helper.
- Kept the existing `BetPricing` fields (`HasDevig`, `DevigFairProb`, `DevigEdge`, `DevigNote`) and "De-vig fair" note wording so the bet page copy and existing handler assertions stayed stable.

## Open issues

- `TestOnlyTheAnalyzerTurnsPricesIntoChances` currently allowlists six `internal/web` files, `internal/board/explorer.go`, and other raw-price consumers. Phases 2 to 4 should remove the pending display entries as those surfaces convert; permanent entries for bankroll fallback, price spectrum, popularity sorting, live-progress fallback, sandbox seeding, offline eval, and Record Book vs-odds lift stay with their reasons.

## Next-phase notes

- Use `analyzer.HitChanceFromPrice(odds)` for a single book's break-even implied chance in `PriceChanceView` and book rows; no `internal/web` file should remain on the guard allowlist at the end.
- `BuildPricing`'s signature is now `BuildPricing(odds, row, homeBook, hit, marketFair)`; callers outside `research.LoadBet` need to supply the bet's `HitChance` and whether a real market fair reference exists.

## Commit

refactor(research): use HitChance for bet edge

Delete the second de-vig on the research bet page so its edge compares the analyzer's HitChance with the best cached price's implied chance. Add a guard test that keeps price-to-chance math inside the analyzer seam, with reasoned exceptions for display files still to convert.
