# Task 1 handoff

## Done

- Added `LegVisible` in `internal/slips/view.go` with the initial `ViewStore` slice (`GamesForWeek`), applying reveal and owner visibility and rejecting legs from another slip.
- Updated `loadLeg` in `internal/web/slips.go` so hidden legs answer 404 on edit, update, vote, result, and delete.
- Added `TestVersusHiddenLegAnswersNotFoundOnEveryLegRoute`, which exercises all five routes as the opponent before and after reveal and checks that nothing mutates before reveal.

## Deviations

None.

## Open issues

- `ViewStore` currently contains only `GamesForWeek`; Task 2 should extend it with the methods the `Picks`/`View` loaders need.

## Next-phase notes

- `LegVisible` returns true early for non-Versus slips, non-open Versus slips, wrong-slip legs (false), and an open Versus owner's own leg without loading games. Only a non-owner on an open Versus slip queries week games.
- The new web test uses `newVersusLobbyFixture` and its injected clock; the same fixture pattern should work for the Task 4 route walk.

## Commit

fix(web): 404 hidden Versus legs on leg routes

Hidden Versus legs leaked through the edit, update, vote, result, and delete routes because loadLeg only checked group membership. LegVisible now applies the same reveal rule as the slip page so hidden legs answer 404 without confirming the ID.
