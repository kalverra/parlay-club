# Phase 3: Phase 3: Move the remaining screens

## Done

### Task 5: Move the slip page, share page, activity feed, export, and wager form.

- Slip page, share page, share-card partial, and export now call `slips.LoadView`; `buildSlipPage` reads `Revealed`, `Visible`, `Games`, `WeekGames`, `Next`, `LiveMode`, `LegCount`, and `Members` from the view instead of loading members, legs, and games and calling the rules by hand.
- `applyVersusMemberState`, `filterVersusActivity`, `siblingSlips`, and `siblingSummary` now read `slips.MemberState` and `LegCount`; the current slip's sibling summary no longer needs raw legs.
- Activity feed loads a `View` for Versus slips and switches its existing activity filter on `View.Revealed`.
- Export scopes legs from `Picks` (`Visible` for Co-Op, `Mine` for Versus) and uses `View.LiveMode`; wager form loads `Picks` with `GamesNever` and reads `Mine` for Versus, `Visible` otherwise.

### Task 6: Move Live, home, group overview, sibling slips, and the add sheet to `LoadViews`.

- Live loads all active slips through `slips.LoadViews`, reuses the week games it already fetched, and builds cards and member state from `View` instead of raw members, legs, and hand-written reveal/next-step rules.
- Home's group summary and the group overview now use `LoadViews`; group overview batches active-week and recent slips in one call and reads `Next`, `Members`, `Visible`, and `LegCount` from the views.
- Sibling slips load the other slips with one `LoadViews` call using the current week's games, and the sibling summary reads `MemberState` and `LegCount`.
- The add sheet filters open slips in scope and loads them with `LoadViews`, using `View.Next` and `View.Mine` for eligibility and pick counts.
- Removed the temporary `slipMemberStates` helper, and updated the group overview unit tests to construct `slips.View` values.

### Phase review fix

- Removed the duplicate DB timing from `siblingSlips`; its caller already times the whole call.
- Simplified `loadGroupWeekOverviews` slip dedupe to append active week slips directly and check recent slips only.
- Documented that only active week views in `loadGroupWeekOverviews` carry reliable games, `Next`, `LiveMode`, and `Revealed`.

## Deviations

### Task 5

- Activity feed only calls `LoadView` for Versus slips so non-Versus feeds keep their existing zero extra queries. Wager form calls `LoadPicks` before `WagerForUser`; success paths still issue one legs query.
- Added a temporary `slipMemberStates` helper in `modes.go` so Live and sibling slips can still build `MemberState` from raw rows until Task 6 moves them to `LoadViews`.
- `loadSlipBoardGroups` no longer takes a separate raw legs slice; the revealed Versus board uses `Visible`, which is all legs when `Revealed` is true.

### Task 6

- Group overview combines active-week and recent slips into a single `LoadViews` call with only the active week's games supplied. Recent graded/closed slips do not need games for member counts or Versus outcome stamps.
- `groupOverviewInput` now carries `RecentSlipViews` instead of separate recent member-count and leg maps, and `groupOverviewSlip` embeds `slips.View`.

## Open issues

### Task 5

- `siblingSlips` still loads raw `SlipMembers` and `LegsForSlip` for sibling slips. Task 6 must move it to `LoadViews` before the Phase 4 call guard lands.
- `live.go` still builds `slipMemberStates` from `prep.members` and `prep.visibleLegs` for `applyVersusMemberState`.
- `renderSlip` and `renderPanel` still load the slip once via `buildSlipPage` and once via `exportView`, as before.

### Task 6

- `slipMemberCounts` in `home.go` still loads `SlipMembers` for Record Book callers, not the home page.
- Live still passes `View.Visible` into the revealed Versus board and live evaluation; that is the viewer-scoped slice, not raw opponent legs.

## Next-phase notes

### Task 5

- Task 6 can pass `View.Members` directly to `applyVersusMemberState` and `LoadViews` output to the sibling switcher; `slipMemberStates` should then be removable.
- `filterVersusActivity` and `siblingSummary` now take `[]slips.MemberState`.
- `scopeExportLegs` takes `slips.Picks` and returns the viewer's legs plus the locked flag.

### Task 6

- Task 6 clears the remaining raw `SlipMembers`/`LegsForSlip` loads from Live, home, group overview, sibling slips, and the add sheet; `slipMemberStates` is gone.
- The add sheet still uses pure `FilterGamesForSlip` on the target game to skip irrelevant open slips before calling `LoadViews`; it does not read or filter legs.
- Group overview's `gamesByWeek` map intentionally has only the active week, so older recent slips rely on their graded/closed status for reveal rather than loaded games.

## Files touched

- `internal/web/export.go`
- `internal/web/home.go`
- `internal/web/home_overview_test.go`
- `internal/web/live.go`
- `internal/web/modes.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 4.5s, test 6.7s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
