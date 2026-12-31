## Done

- Added `internal/eval/pairread.go` with `PairState` (`PairLinked`, `PairNoLink`, `PairNotMeasured`), `PairRead`, and the pure `ReadPairs(legs, estimates)` reader.
- `ReadPairs` skips `book_refuses` pairs, applies the not-measured rules (OTHER market, missing non-total team, missing chance, alternate spread, missing estimate, chance outside the archetype's side range), classifies linked pairs by interval, 2-point lift, and whole-percent difference, and returns linked pairs by strongest absolute shrunk lift first, then no-link and not-measured pairs in slip order.
- Added shared slip-side favorite resolution that ignores alternate spread lines, and used the existing `gameFavDogTeams`, `pairArchetype`, and `analyzer.Lint` paths so reader and estimator names cannot drift.
- Added state table tests covering every rule, boundary chances, 1.9/2.1 lifts, zero-touching intervals, clamped ranges, swapped chance-range sides, ordering, and a name-agreement test over a fixture slate covering spreads, moneylines, totals, same-player, same-team, and opponent pairs in both leg orders.

## Deviations

- The design's "rounded observed and expected percents differ" guard can never trigger once the 2-point lift rule passes, because adding 2 or more points always changes the rounded whole percent. The guard is implemented as written and tested directly on `pairLinkedState`; the `ReadPairs` table covers the reachable linked, no-link, and not-measured cases.

## Open issues

None.

## Next-phase notes

- `PairRead.A` and `PairRead.B` are leg IDs in slip order; all metrics are zero for `PairNotMeasured`.
- Linked pairs are sorted by `math.Abs(ShrunkLiftPct)` descending. `LowPct` and `HighPct` are clamped to 0–100; `ObservedPct` is `ExpectedJointPct + ShrunkLiftPct`.
- `ReadPairs` omits `book_refuses` pairs entirely and returns no reads for slips with no same-game pairs. Phase 2's empty-body handling can just check `len(reads) == 0`.
- `slipFavDogTeams` drops alternate spreads before calling `gameFavDogTeams` with empty home/away, so a slip's own spread or moneyline resolves the favorite side as designed.

## Commit

feat(eval): read slip pairs against estimates

So the slip screen can show how legs on one ticket move together using the published pair estimates without copying archetype naming. Pairs the books refuse stay out, and unmeasured pairs keep a zero readout.
