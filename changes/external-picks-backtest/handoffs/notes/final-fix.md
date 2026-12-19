## Commit

fix(eval/picks): prevent partial slip settlement and alias proxy miss

Incomplete multi-leg slips could silently settle as stepped-down wins or refunds because missing legs were skipped before payout evaluation and `PrizePicksPayout.Settle` did not enforce the expected tier leg count. Stepped-down 1-active-leg refunds were also misclassified as `Won` or `Partial`, one-sided proxy legs recorded vigged probabilities, aliased `start_of_week` picks passed raw CSV names into proxy matching, and `nflvRowsBySeason` was unused.

## Fixes

- `internal/eval/picks/evaluate.go`:
  - Track `incompleteSlips[sk] = true` whenever a pick belonging to a slip fails to produce a settled result, and skip incomplete slips during settlement.
  - Classify `slipOutcomeRefund` when `active == 0 || math.Abs(ret-1.0) < floatEpsilon`.
  - Populate `SlateLeg.FairProb` only when `rep.Hit.NoVig` is true.
  - Return the canonical player name from `resolvePlayer` and pass it as `proxyPick.Player` into `mapper.Map`.
  - Remove dead `nflvRowsBySeason` map from `loadBacktestIndex`.
- `internal/eval/picks/payout.go`:
  - Reject mismatched leg counts (`len(results) != n`) in `PrizePicksPayout.Settle`.
- `internal/eval/picks/payout_test.go` and `internal/eval/picks/evaluate_test.go`:
  - Add coverage for mismatched PrizePicks leg counts, incomplete `prizepicks` and `parlay` slips, stepped-down 1-active-leg refunds, and aliased `start_of_week` proxy resolution.
  - Set `HomeESPNID: "2"` in `seedDualGradingFixture` so `replay.LoadArchivedGameRoster` loads the archived pre-kickoff roster and its aliases.
