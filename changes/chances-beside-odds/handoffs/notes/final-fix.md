# Final fix

## Done

- Added `architecture` to the proposal's `amends` list so the guarded `ARCHITECTURE.md` edit is accepted.
- Wrapped the Sweat Autopsy in `SlipAutopsyView` and render `DecidingOdds` through `price-chance` using the deciding leg's pre-game chance on slip panels and share pages.
- Added `implied` percentages beside weekly award prices (`Best hit`, `Longest hit of the week`, Terrorist leg, `Cashed +X`), the Scared Money average-odds tag, and the boost chip's actual combined price.
- Expanded `TestFormatOddsCallSitesAreListed` to cover `formatAmericanOdds` and `formatAutopsyOdds` call sites, added `DecidingOdds` to `priceFieldNames`, and corrected the boost allowlist reasons.
- Built split-line `Raw` titles from each item's `PriceChance.AriaLabel` and updated split-line tests to assert the visible `price-chance` markup.
- Renamed the live Versus chance test and added assertions that busted rows/tickets show `pre-game` on combined and `Hit` prices while alive rows do not.
- Updated ARCHITECTURE, odds-math, export, and slips docs to describe markup and prose chances accurately and show the new wager trigger label.

## Commit

fix(web): pair remaining prose and autopsy prices

Autopsy, weekly awards, tags, and the boost chip still printed bare prices, while the guards missed alternative odds formatters and the split-line title duplicated price formatting. Route those prices through the shared chance display or prose helper, strengthen the guards, and correct the docs.
