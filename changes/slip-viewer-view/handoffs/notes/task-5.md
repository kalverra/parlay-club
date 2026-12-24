# Task 5 handoff

## Done

- Slip page, share page, share-card partial, and export now call `slips.LoadView`; `buildSlipPage` reads `Revealed`, `Visible`, `Games`, `WeekGames`, `Next`, `LiveMode`, `LegCount`, and `Members` from the view instead of loading members, legs, and games and calling the rules by hand.
- `applyVersusMemberState`, `filterVersusActivity`, `siblingSlips`, and `siblingSummary` now read `slips.MemberState` and `LegCount`; the current slip's sibling summary no longer needs raw legs.
- Activity feed loads a `View` for Versus slips and switches its existing activity filter on `View.Revealed`.
- Export scopes legs from `Picks` (`Visible` for Co-Op, `Mine` for Versus) and uses `View.LiveMode`; wager form loads `Picks` with `GamesNever` and reads `Mine` for Versus, `Visible` otherwise.

## Deviations

- Activity feed only calls `LoadView` for Versus slips so non-Versus feeds keep their existing zero extra queries. Wager form calls `LoadPicks` before `WagerForUser`; success paths still issue one legs query.
- Added a temporary `slipMemberStates` helper in `modes.go` so Live and sibling slips can still build `MemberState` from raw rows until Task 6 moves them to `LoadViews`.
- `loadSlipBoardGroups` no longer takes a separate raw legs slice; the revealed Versus board uses `Visible`, which is all legs when `Revealed` is true.

## Open issues

- `siblingSlips` still loads raw `SlipMembers` and `LegsForSlip` for sibling slips. Task 6 must move it to `LoadViews` before the Phase 4 call guard lands.
- `live.go` still builds `slipMemberStates` from `prep.members` and `prep.visibleLegs` for `applyVersusMemberState`.
- `renderSlip` and `renderPanel` still load the slip once via `buildSlipPage` and once via `exportView`, as before.

## Next-phase notes

- Task 6 can pass `View.Members` directly to `applyVersusMemberState` and `LoadViews` output to the sibling switcher; `slipMemberStates` should then be removable.
- `filterVersusActivity` and `siblingSummary` now take `[]slips.MemberState`.
- `scopeExportLegs` takes `slips.Picks` and returns the viewer's legs plus the locked flag.

## Commit

refactor(web): load slip screens from viewer views

The slip page, share page, activity feed, export, and wager form read raw legs and games by hand, so privacy depended on each screen remembering the reveal and scope rules. They now use LoadView and LoadPicks, keeping opponent legs inside internal/slips.
