# Task 2 handoff

## Done

- Added `Picks`, `MemberState`, `View`, `GameLoad`, and the four viewer loaders (`LoadPicks`, `LoadView`, `LoadViews`, and the extended `LegVisible`) in `internal/slips/view.go`, with `ViewStore` extended to the legs, members, and batched game queries.
- `LoadViews` batches legs with `LegsForSlips`, loads week games once with `GamesForWeeks` when no map is passed, and keeps per-slip members.
- Moved `slipLiveMode` and `hasActiveGames` into `internal/slips` as `LiveMode` (with unexported `hasActiveGames`) and updated the web, Live, and export callers.
- Added a table test over mode, status, reveal, viewer, scope, `Visible`, `Mine`, `Next`, and `Members`, plus call-count tests pinning the loader queries and `LiveMode` coverage.

## Deviations

None.

## Open issues

- `LoadView` currently loads members after legs and games; `LoadViews` still reads members one slip at a time because storage has no batch member query.

## Next-phase notes

- `Picks.WeekGames` holds every week game, `Picks.Games` holds the slip-scoped subset, and both are nil when the chosen `GameLoad` skipped games.
- `GamesWithLegs` matches the pick detail's current condition: Versus always, Co-Op only when open with legs. `GamesForReveal` loads only for an open Versus slip; `GamesNever` leaves an open Versus slip hidden with only the viewer's own legs visible.
- `View.Members` embeds `db.SlipMember` and adds `LegCount` and `EntryValid`, computed from raw legs inside the package so opponent legs never leave it. `View.Next` and `View.LiveMode` use one `now` and the same loaded games.
- `LiveMode` keeps the original signature, including `hasUser`, and the signed-out locked fallback reads the first member's step.

## Commit

feat(slips): add viewer loads and LiveMode

Screens need one read that applies reveal, scope, member state, and next-step rules without exposing raw opponent legs. The loaders now keep the rules and raw legs in the slips package, and LiveMode moves there alongside them.
