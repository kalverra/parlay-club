# Task 3 handoff

## Done

- Moved the pick page, detail, dock, and highlights to `LoadView`, and the pick slate and row refresh to `LoadPicks` with `GamesAlways`, `GamesWithLegs`, and `GamesForReveal` as chosen in the design.
- `dockFrom` now takes a `slips.View` (plus the request's `now`) and builds member names from `View.Members` instead of loading members itself; every pick screen now uses `View.Mine`, `View.Visible`, `View.Games`, `View.Next`, and `View.LegCount`.
- Dropped the hand-written `VisibleLegsForViewer`, `legsForUser`, `FilterGamesForSlip`, `SlipMembers`, `NextStep`, and separate `LegsForSlip`/`GamesForWeek` loads from the pick page, slate, detail, dock, row refresh, and highlights paths.
- Changed `slipBoardRows` to take `slips.Picks` so it reads scoped games and `Mine` directly, and added `memberStateNames` for building analyzer owner names from `View.Members`.

## Deviations

None.

## Open issues

- `playerHandlers.loadSlipPlayer` still loads raw legs for the research request, and now also calls `LoadView` for the dock because `dockFrom` takes a `View`. Task 4 should move the player page/body to `Picks` and remove that duplicate load.

## Next-phase notes

- `LoadView` also runs for the player page's dock, so the player page currently reads week games twice until Task 4 takes `Picks` in research.
- `slipBoardRows` now accepts `slips.Picks`; the cache-reuse unit test constructs the value directly.
- `pickDetailData` still validates the requested game against the slip's scope with `FilterGamesForSlip` on the single game, because `GamesWithLegs` does not load games for a closed Co-Op slip with no legs.
- `syncPickScope` in `pick.go` still uses `FilterGamesForSlip` to find upcoming games for refresh scheduling; it does not read or filter legs.

## Commit

refactor(web): load pick screens from viewer views

The pick page, slate, detail, row refresh, dock, and highlights each filtered legs and scope by hand, so privacy depended on every handler remembering the rules. They now read Picks and View from internal/slips, keeping opponent legs inside that package before the Versus reveal.
