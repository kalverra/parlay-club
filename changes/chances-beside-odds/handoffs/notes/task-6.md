## Done

- Quick-add prop chips, research explorer cards, standalone player research options, research bet previews and snapshots, the full bet page, sportsbook export links, and solo draft home cards now render the shared `price-chance` partial with chances from the analyzer seam.
- Removed the last `parlay.ImpliedProb` calls from `internal/web` and the explorer's separate `ImpliedPct` calculation; the analyzer guard allowlist no longer lists any `internal/web` file.
- Removed `partials.html` and `research_bet.html` from the template guard's unconverted list, leaving only the Phase 4 Record Book, recap, and market-eval templates.
- Added handler tests covering fair and implied quick-add chips, per-book snapshot and all-books chances, research card and player-page prices, export link chances, and draft home card combined chances with and without loaded odds.

## Deviations

- The props loader does not grade rows because it calls `LoadGame` without signals. `games.go` now resolves each quick-add row's chance with `analyzer.FairProbResolver` over the odds already loaded, rather than adding a signals load.
- Research cards, player research options, the bet page header, and related bet cards already render review chance pills, so their `PriceChance` views hide the duplicate chance text with `withoutChance`. The preview's top pair still shows the bet's fair chance because it has no review pill.
- Each bet book row and snapshot card shows its own price with the implied chance for that price, while the bet summary keeps the bet's fair HitChance. Consensus, best, and home-book cards follow the same implied-per-price rule.
- `ResearchCardView`, `BetPreviewView`, `BetPricingView`, `BetBookView`, `PlayerResearchOptionView`, `ExportLinkView`, `GameLineView`, and `DraftSlipCard` gained `PriceChance` fields; legacy implied strings remain populated from `HitChanceFromPrice` where existing code references them but templates no longer print them.

## Open issues

- None.

## Next-phase notes

- Phase 4's remaining template-guard entries are `market_eval.html`, `recap.html`, `record_group.html`, `record_member.html`, `record_parts.html`, and `record_profile.html`.
- Record Book replay chances can reuse `cachedLegSummaries` and `settledLegHits` in `internal/web/leg_chances.go`; they never wait for a cold replay cache.
- `internal/web` now has no allowlisted raw implied-probability calls; break-even chances for one book's price should go through `analyzer.HitChanceFromPrice` or `FairProbResolver.HitChance`.

## Commit

feat(web): pair remaining prices with chances

Quick-add chips, research prices and book snapshots, export links, and home cards still showed bare prices. They now draw the shared chance pair from the analyzer seam, labeling per-book prices implied so every visible price shows what it needs to hit.
