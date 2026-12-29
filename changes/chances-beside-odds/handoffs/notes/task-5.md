## Done

- Locked, live, finished, Versus, share, and live-panel leg rows now render the shared `price-chance` partial, resolved from the slip review, the live resolver, or the replay cache.
- Combined prices on open, locked, graded, Versus lobby/ticket headers, share headers, live headers, and slip highlights show `analyzer.CombineHitChances` over their legs, labeled `implied` only when a leg fell back to a raw price.
- Finished legs without a live pair show their pre-game chance (replayed when cached, otherwise `implied pre-game`); scheduled legs on live slips hide the Before/Now pair and show their pre-game chance; live legs keep Before/Now and print only the price.
- Added handler tests for locked, live/scheduled/finished, Versus, and share states plus internal tests for warm replay, cold fallback, and breakdown parity, and updated `docs/concepts/slips.md`.

## Deviations

- Converted the slip highlights strip's leg rows and combined parlay price as well: Task 3's guard note assigned highlight surfaces to Phase 3 and Task 6 does not name them.
- Extended `PriceChanceView` with `Qualifier` (`pre-game`), `Prefix` (`Hit`), and `Suffix` (`combined`), and added a `withoutChance` template helper for rows that already render a review chance pill.
- Updated existing expectations in `slips_test.go` where the old implied combined label became the fair combined chance and a graded pending leg now shows `pre-game`.

## Open issues

- `templates/partials.html` stays in `TestTemplatesPairEveryPriceWithAChance`'s unconverted list for Task 6's export list, quick-add chips, book snapshots, and research prices.

## Next-phase notes

- `cachedLegSummaries` and `settledLegHits` in `internal/web/leg_chances.go` are reusable for Task 4's Record Book replay chances and never wait for a cold cache.
- `PriceChanceView` formatting supports qualifiers, price prefixes, and price suffixes; `withoutChance` is the shared helper for rows with an existing chance pill and is listed in `TestHideChanceIsListed`.
- Live progress blocks now hide Before/Now for `SCHEDULED` and `UNAVAILABLE` legs; `legLivePairShowing` is the matching Go predicate.

## Commit

feat(web): pair slip prices with chances

Slip, live, share, and Versus rows still printed bare prices, and combined prices used the raw implied math. Every priced leg and combined price now draws the shared chance pair from the analyzer seam, keeping the live Before/Now pair as the only chance on live legs.
