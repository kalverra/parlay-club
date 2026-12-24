# Phase 1 Fix

## Done

- Added `revealPending(slip)` in `internal/slips` and used it in `LegVisible`, `gamesRequested`, and `IsVersusRevealed`.
- Simplified `LoadViews` to collect every `slip.WeekID` and call `GamesForWeeks` once, relying on the store to filter and dedupe.
- Deleted the dead `slip.ID != leg.SlipID` guard in `loadLeg`.
- Renamed `visible` to `canSee` in `loadLeg` and regenerated `web/static/app.css`, which is now unchanged from HEAD.
- Added `LegVisible` test cases for a leg from another slip and an open Versus slip with no week games.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(slips): close reviewer gaps in the viewer loads

Deduplicate the reveal-pending rule and week-game batching so later handlers share one source of truth. The rename in `loadLeg` also keeps Tailwind from emitting a stray utility into the committed CSS.
