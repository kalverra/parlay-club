# Phase 1: Phase 1: Read a slip's pairs

## Done

### Task 1: Change `gameFavDogTeams` to take legs and the two teams, and prove the estimator's…

- `gameFavDogTeams` now takes `[]PairLeg` plus the home and away team names; the estimator and linter adapt their `EvaluatedLeg` slices through `pairLegsFrom`.
- Added the shared `PairLeg` view (`Leg`, `Chance`, `Alt`) and changed `otherGameTeam` to take the two team names directly.
- Added `TestGameFavDogTeams` for spread resolution and moneyline fallback, and `TestPairDiscoveryOutputWithSpreadAndMoneylineFallback` pinning the estimator's full archetype output and key counts/lifts for a fixture covering spreads, moneylines, totals, and same-team props.
- Checked the fixture's marshaled summary before and after the refactor: identical.

### Task 2: Add `ReadPairs` with its state rules, chance-range check, and ordering, plus the state…

- Added `internal/eval/pairread.go` with `PairState` (`PairLinked`, `PairNoLink`, `PairNotMeasured`), `PairRead`, and the pure `ReadPairs(legs, estimates)` reader.
- `ReadPairs` skips `book_refuses` pairs, applies the not-measured rules (OTHER market, missing non-total team, missing chance, alternate spread, missing estimate, chance outside the archetype's side range), classifies linked pairs by interval, 2-point lift, and whole-percent difference, and returns linked pairs by strongest absolute shrunk lift first, then no-link and not-measured pairs in slip order.
- Added shared slip-side favorite resolution that ignores alternate spread lines, and used the existing `gameFavDogTeams`, `pairArchetype`, and `analyzer.Lint` paths so reader and estimator names cannot drift.
- Added state table tests covering every rule, boundary chances, 1.9/2.1 lifts, zero-touching intervals, clamped ranges, swapped chance-range sides, ordering, and a name-agreement test over a fixture slate covering spreads, moneylines, totals, same-player, same-team, and opponent pairs in both leg orders.

## Deviations

### Task 2

- The design's "rounded observed and expected percents differ" guard can never trigger once the 2-point lift rule passes, because adding 2 or more points always changes the rounded whole percent. The guard is implemented as written and tested directly on `pairLinkedState`; the `ReadPairs` table covers the reachable linked, no-link, and not-measured cases.

## Open issues

None.

## Next-phase notes

### Task 1

- `PairLeg` lives in `internal/eval/pairs.go`; Phase 2 can use it directly in `pairread.go` without another signature change.
- `gameFavDogTeams` still keeps the estimator's chance-gated moneyline fallback (`Chance > 0.5` to name the favorite from a negative line; positive lines name the dog and infer the favorite from the teams), so reader legs need `Chance` populated. `PairLeg.Alt` is present for Phase 2 but unused here.

### Task 2

- `PairRead.A` and `PairRead.B` are leg IDs in slip order; all metrics are zero for `PairNotMeasured`.
- Linked pairs are sorted by `math.Abs(ShrunkLiftPct)` descending. `LowPct` and `HighPct` are clamped to 0–100; `ObservedPct` is `ExpectedJointPct + ShrunkLiftPct`.
- `ReadPairs` omits `book_refuses` pairs entirely and returns no reads for slips with no same-game pairs. Phase 2's empty-body handling can just check `len(reads) == 0`.
- `slipFavDogTeams` drops alternate spreads before calling `gameFavDogTeams` with empty home/away, so a slip's own spread or moneyline resolves the favorite side as designed.

## Files touched

- `internal/eval/eval.go`
- `internal/eval/pairread.go`
- `internal/eval/pairread_internal_test.go`
- `internal/eval/pairs.go`
- `internal/eval/pairs_favdog_internal_test.go`
- `internal/eval/tickets.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint reused, test 6.7s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
