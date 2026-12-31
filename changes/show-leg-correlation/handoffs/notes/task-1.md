## Done

- `gameFavDogTeams` now takes `[]PairLeg` plus the home and away team names; the estimator and linter adapt their `EvaluatedLeg` slices through `pairLegsFrom`.
- Added the shared `PairLeg` view (`Leg`, `Chance`, `Alt`) and changed `otherGameTeam` to take the two team names directly.
- Added `TestGameFavDogTeams` for spread resolution and moneyline fallback, and `TestPairDiscoveryOutputWithSpreadAndMoneylineFallback` pinning the estimator's full archetype output and key counts/lifts for a fixture covering spreads, moneylines, totals, and same-team props.
- Checked the fixture's marshaled summary before and after the refactor: identical.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `PairLeg` lives in `internal/eval/pairs.go`; Phase 2 can use it directly in `pairread.go` without another signature change.
- `gameFavDogTeams` still keeps the estimator's chance-gated moneyline fallback (`Chance > 0.5` to name the favorite from a negative line; positive lines name the dog and infer the favorite from the teams), so reader legs need `Chance` populated. `PairLeg.Alt` is present for Phase 2 but unused here.

## Commit

refactor(eval): share game fav/dog team lookup

So the slip pair reader can resolve favorites from its own legs instead of copying the archetype logic. The estimator's output stays unchanged.
