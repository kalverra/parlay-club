## Done

- `record.MemberBet`, highlight `ProfileLeg`s, `WorstBeat`s, and Versus match history carry replayed `analyzer.HitChance` values from cached `LegSummaries`, falling back to `analyzer.HitChanceFromPrice` when a summary is missing.
- Record Book member bet rows, highlight cards, worst-beat cards, Versus match history (legs, combined odds, and `Hit` price), leaderboard/member average odds, the report's price-tag average odds, Market-Wide Eval average odds, and weekly recap combined/winning prices now render the shared `price-chance` partial.
- Settled Record Book leg and ticket chances carry the `pre-game` qualifier, while average odds and the weekly recap label stored-price chances `implied`.
- Emptied `TestTemplatesPairEveryPriceWithAChance`'s unconverted list and updated `docs/concepts/record-book.md`.
- Added handler and unit tests for a pruned settled week, a cold replay cache that never replays on main pages, Versus history pairing and fallback, profile chance propagation, recap prices, and Market-Wide Eval average odds.

## Deviations

- Replay deliberately excludes Versus slips (`TestLoadDatasetExcludesVersusSlips`), so real Versus history has no `LegSummaries` entries. The record service still loads cached grades and attaches `LegHits` when summaries exist, but Versus history falls back to stored-price `implied` chances in practice; tests cover both the carry path and the fallback.
- Applied the finished-leg `pre-game` qualifier to Record Book leg, highlight, worst-beat, and Versus-history pairs so their chances cannot read as results, matching settled slip rows.

## Open issues

- None.

## Next-phase notes

- All template guard unconverted entries are gone; `TestTemplatesPairEveryPriceWithAChance` now enforces every template.
- `loadVersusSeason` reads cached replay grades only and never triggers replay; `record.VersusMemberMatch.LegHits` is the per-leg chance map for Versus display.
- Weekly recap and average-leg-odds prices intentionally use stored-price implied chances (`priceChanceFromPrice`), not replayed fair chances.

## Commit

feat(record-book): pair prices with chances

Record Book legs, highlights, worst beats, average odds, and the weekly recap still printed bare prices. They now show the replayed or stored-price chance beside every price, keeping the fair chance after odds are pruned and labeling cold-cache fallbacks implied.
