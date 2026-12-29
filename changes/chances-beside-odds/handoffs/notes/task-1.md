# Task 1 handoff

## Done

- Added `FairProbResolver.HitChance`, `CombineHitChances`, and `HitChanceFromReplay` in `internal/analyzer`, sharing one `HitChance` builder so fair, implied, and replayed chances get the same percent, band, summary, and payout fields.
- Routed `ForLegs`, `BuildChanceBreakdown`, `ResolvePickHitPct`, `probToHitPct`, and `rowHitProb` through the widened seam. Board rows now read `Report.Hit` only and no longer fall back to raw odds.
- Resolved the pick-swap candidate through `FairProbResolver.HitChance` using that game's stored odds, and removed the swap preview's raw-odds fallback.
- Added table tests for resolver hit chances, combined chances, replayed chances, Versus pick percentages, and a handler test proving an identical swap keeps the combined chance unchanged.
- Existing live, Versus, replay, and analyzer tests pass unchanged; lint passes.

## Deviations

None.

## Open issues

- `TrayLegView.RawOdds` is no longer read by the swap preview, but it stays for the price-and-chance display work in later phases.
- `HitChanceFromReplay` is ready for the Record Book but is not wired into its views until Phase 4.

## Next-phase notes

- `CombineHitChances` returns an invalid chance when any input leg is invalid, so callers that need to skip unpriced legs must filter them first (as `BuildChanceBreakdown` does).
- Board rows must be scored (`board.ScoreRows`) for `RowHitPct` and hit sorting to see a chance; there is no raw-price fallback anymore.
- `ResolvePickHitPct` now calls the resolver even when it is nil, which returns the implied chance for games/odds without a benchmark.
- `swapCandidateHitChance` accepts either `market` or the older `market_type` query name and reads `Store.OddsForGame` for the candidate's game.

## Commit

refactor(analyzer): widen hit-chance seam

Widen the existing fair-reference resolver so callers can read the full HitChance, combine leg chances, and rebuild replayed chances from one place instead of repeating raw-price fallbacks. This lets campaign price-chance displays use one source of truth and gives Versus picks and swap previews the same fair chance as reviewed legs.
