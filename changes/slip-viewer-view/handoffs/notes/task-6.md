# Task 6 handoff

## Done

- Live loads all active slips through `slips.LoadViews`, reuses the week games it already fetched, and builds cards and member state from `View` instead of raw members, legs, and hand-written reveal/next-step rules.
- Home's group summary and the group overview now use `LoadViews`; group overview batches active-week and recent slips in one call and reads `Next`, `Members`, `Visible`, and `LegCount` from the views.
- Sibling slips load the other slips with one `LoadViews` call using the current week's games, and the sibling summary reads `MemberState` and `LegCount`.
- The add sheet filters open slips in scope and loads them with `LoadViews`, using `View.Next` and `View.Mine` for eligibility and pick counts.
- Removed the temporary `slipMemberStates` helper, and updated the group overview unit tests to construct `slips.View` values.

## Deviations

- Group overview combines active-week and recent slips into a single `LoadViews` call with only the active week's games supplied. Recent graded/closed slips do not need games for member counts or Versus outcome stamps.
- `groupOverviewInput` now carries `RecentSlipViews` instead of separate recent member-count and leg maps, and `groupOverviewSlip` embeds `slips.View`.

## Open issues

- `slipMemberCounts` in `home.go` still loads `SlipMembers` for Record Book callers, not the home page.
- Live still passes `View.Visible` into the revealed Versus board and live evaluation; that is the viewer-scoped slice, not raw opponent legs.

## Next-phase notes

- Task 6 clears the remaining raw `SlipMembers`/`LegsForSlip` loads from Live, home, group overview, sibling slips, and the add sheet; `slipMemberStates` is gone.
- The add sheet still uses pure `FilterGamesForSlip` on the target game to skip irrelevant open slips before calling `LoadViews`; it does not read or filter legs.
- Group overview's `gamesByWeek` map intentionally has only the active week, so older recent slips rely on their graded/closed status for reveal rather than loaded games.

## Commit

refactor(web): move remaining screens to views

Live, home, group overview, sibling slips, and the add sheet were still loading raw members and legs and repeating the reveal rules. They now use LoadViews so opponent legs stay inside internal/slips.
