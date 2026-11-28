# Final fix: accept `RUSH_REC_YDS` in seed history

## Done

- Added `"RUSH_REC_YDS"` to the `knownMarket` case list in `internal/seed/seed.go`, so a seed file leg with
  `market: RUSH_REC_YDS` no longer fails validation with "is not a market the app knows".
- Added `TestLoadAcceptsARushRecYdsLeg` in `internal/seed/seed_test.go`. It loads a history file with a
  `RUSH_REC_YDS` leg and checks the stored market, player, line, leg result, and slip result.

## Deviations

None.

## Open issues

None.

## Commit

Accept RUSH_REC_YDS legs in seed history

The seed loader keeps its own market allowlist, and it still stopped at the original eight player props. That made the shipped market usable everywhere except history and sandbox seeds, which rejected the leg outright. The allowlist and its test now match the rest of the app.
