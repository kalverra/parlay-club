---
slug: slip-viewer-view
run: 20261224-185706-slip-viewer-view
outcome: done
generated: 2026-12-29T01:39:17Z
---

# Run summary: slip-viewer-view

## Outcome

- Status: done
- Branch: slip-viewer-view
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 13
- Duration: 40m51s
- Cost: $3.63
- Fresh input tokens: 1344504
- Cache read tokens: 32991333
- Cache write tokens: 536163
- Output tokens: 335443

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 6454675 | $3.17 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 28752768 | $0.46 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 2h47m | 93% |
| Worker commands | 2m15s | 1% |
| Gate checks | 3m14s | 2% |
| Review | 6m18s | 4% |
| Overlap | 2h18m | 77% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 3 | 23s |
| `gofmt -w internal/slips/versus.go internal/slips/view.go internal/slips/versus_test.go internal/web/versus_call_guard_test.go internal/web/versus_route_walk_test.go && go test ./internal/slips -run 'TestRevealAndPicksVisibility` | lint | 1 | 12s |
| `go test -short ./internal/web/ && golangci-lint run ./internal/web/...` | test | 1 | 9s |
| `gofmt -w internal/web/live.go internal/web/home.go internal/web/slips.go internal/web/modes.go internal/web/research.go internal/web/home_overview_test.go && go test -short ./...` | lint | 1 | 8s |
| `go test -short ./internal/web/... ./internal/slips/... ./internal/research/...` | test | 2 | 8s |

Duplicate work:

- `go test -short ./...`: 3 runs, 23s; the gate ran `test` 12 times, 1m22s.
## Phases

### Phase 1: Close the leak and add the view

Tasks:

- [x] Add `LegVisible` and use it in `loadLeg`, so a hidden Versus leg answers 404 on every `/legs/{id}` route. Test edit, update, vote, result, and delete as the opponent before and after the reveal.
- [x] Add `Picks`, `View`, and their loaders to `internal/slips` with the table test and the call-count test. Move `slipLiveMode` and `hasActiveGames` in as `LiveMode`.

Phase totals: 3 checkpoints, 7m30s, $0.66, 6062915 input / 74455 output / 5688172 cache read / 91098 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add `LegVisible` and use it in `loadLeg`, so a hidden Versus leg answers 404 on every…

- Added `LegVisible` in `internal/slips/view.go` with the initial `ViewStore` slice (`GamesForWeek`), applying reveal and owner visibility and rejecting legs from another slip.
- Updated `loadLeg` in `internal/web/slips.go` so hidden legs answer 404 on edit, update, vote, result, and delete.
- Added `TestVersusHiddenLegAnswersNotFoundOnEveryLegRoute`, which exercises all five routes as the opponent before and after reveal and checks that nothing mutates before reveal.

### Task 2: Add `Picks`, `View`, and their loaders to `internal/slips` with the table test and the…

- Added `Picks`, `MemberState`, `View`, `GameLoad`, and the four viewer loaders (`LoadPicks`, `LoadView`, `LoadViews`, and the extended `LegVisible`) in `internal/slips/view.go`, with `ViewStore` extended to the legs, members, and batched game queries.
- `LoadViews` batches legs with `LegsForSlips`, loads week games once with `GamesForWeeks` when no map is passed, and keeps per-slip members.
- Moved `slipLiveMode` and `hasActiveGames` into `internal/slips` as `LiveMode` (with unexported `hasActiveGames`) and updated the web, Live, and export callers.
- Added a table test over mode, status, reveal, viewer, scope, `Visible`, `Mine`, `Next`, and `Members`, plus call-count tests pinning the loader queries and `LiveMode` coverage.

### Phase review fix

- Added `revealPending(slip)` in `internal/slips` and used it in `LegVisible`, `gamesRequested`, and `IsVersusRevealed`.
- Simplified `LoadViews` to collect every `slip.WeekID` and call `GamesForWeeks` once, relying on the store to filter and dedupe.
- Deleted the dead `slip.ID != leg.SlipID` guard in `loadLeg`.
- Renamed `visible` to `canSee` in `loadLeg` and regenerated `web/static/app.css`, which is now unchanged from HEAD.
- Added `LegVisible` test cases for a leg from another slip and an open Versus slip with no week games.

### Phase 2: Move the pick screens

Tasks:

- [x] Move the pick page, slate, detail, row refresh, dock, and highlights to the new loads, and drop their hand-written filtering.
- [x] Move the player page and body. Research takes `Picks` in its player lines request in place of the slip, raw legs, and viewer ID, and stops loading week games twice.

Phase totals: 3 checkpoints, 7m50s, $0.64, 6348232 input / 65545 output / 5920072 cache read / 97272 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Move the pick page, slate, detail, row refresh, dock, and highlights to the new loads…

- Moved the pick page, detail, dock, and highlights to `LoadView`, and the pick slate and row refresh to `LoadPicks` with `GamesAlways`, `GamesWithLegs`, and `GamesForReveal` as chosen in the design.
- `dockFrom` now takes a `slips.View` (plus the request's `now`) and builds member names from `View.Members` instead of loading members itself; every pick screen now uses `View.Mine`, `View.Visible`, `View.Games`, `View.Next`, and `View.LegCount`.
- Dropped the hand-written `VisibleLegsForViewer`, `legsForUser`, `FilterGamesForSlip`, `SlipMembers`, `NextStep`, and separate `LegsForSlip`/`GamesForWeek` loads from the pick page, slate, detail, dock, row refresh, and highlights paths.
- Changed `slipBoardRows` to take `slips.Picks` so it reads scoped games and `Mine` directly, and added `memberStateNames` for building analyzer owner names from `View.Members`.

### Task 4: Move the player page and body. Research takes `Picks` in its player lines request in…

- `loadSlipPlayer` now loads `slips.Picks` with `LoadPicks` and `GamesAlways` for the body partial, or one `LoadView` for the full player page so the dock and body share that load.
- `research.PlayerLinesRequest` takes `*slips.Picks` in place of the slip, raw legs, viewer ID, and mine; `LoadPlayerLines` reads `WeekGames`, `Games`, `Mine`, and `Visible` from it and no longer calls `GamesForWeek` on the slip path.
- Removed the duplicate `LegsForSlip` and `LoadView` calls from the player loader and updated `player_lines_test.go` to build picks through `slips.LoadPicks`.

### Phase review fix

- Removed `PlayerLinesReport.AllGames` and its assignment, and reworded the struct comment to describe only the dual-book rows.
- Dropped the two `AllGames` assertions from `player_lines_test.go`.
- Removed the `stepIsPick` parameter from `slipBoardRows`, its unreachable `LegCount == 0 && !stepIsPick` clause, and the now-unused `LegCount` literal in `slips_unit_test.go`.

### Phase 3: Move the remaining screens

Tasks:

- [x] Move the slip page, share page, activity feed, export, and wager form.
- [x] Move Live, home, group overview, sibling slips, and the add sheet to `LoadViews`.

Phase totals: 3 checkpoints, 9m52s, $0.81, 11921322 input / 106474 output / 11462520 cache read / 112136 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 4: Lock the door

Tasks:

- [x] Add the route walk and the call guard, and unexport `VisibleLegsForViewer`. Update "Slip modes and Versus slips" in `docs/concepts/slips.md`, and add a short "Versus privacy" section with a diagram under Cross-cutting concerns in `ARCHITECTURE.md`.

Phase totals: 4 checkpoints, 14m57s, $1.19, 10223489 input / 85206 output / 9671787 cache read / 168405 cache write tokens

Checkpoints: task-7, phase-4-review-2, phase-4-review-3, final Review fixes: 2 Integration checks: 0

#### Done

### Task 7: Add the route walk and the call guard, and unexport `VisibleLegsForViewer`. Update…

- Added a call guard test in `internal/web` that parses non-test Go files and fails on any `LegsForSlip`, `LegsForSlips`, or `LegByID` call outside the allowlisted `loadLeg` and manage-slip settings callers.
- Added a route walk test that discovers every registered GET slip or leg route, signs in as the opponent on an unrevealed Versus slip, and checks no response carries the hidden leg's selection, player, player ID, or line; after reveal the same walk sees the pick on the slip page.
- Unexported `VisibleLegsForViewer` to `visibleLegsForViewer` and moved its direct test coverage onto `LoadPicks`.
- Updated "Slip modes and Versus slips" in `docs/concepts/slips.md` and added a "Versus privacy" section with a mermaid diagram under Cross-cutting concerns in `ARCHITECTURE.md`.

### Phase review fix

- `loadLeg` now calls `resolveVisibleLeg` for the single leg lookup, group membership, and `slips.LegVisible` check, then `loadSlip` for active-group handling; the guard allowlist keeps only `resolveVisibleLeg`.
- The route walk now sets `game` and `player_id` alongside the other query values, so `pick/detail` and the research player override actually run.
- The after-reveal walk also asserts the `/research/players/{espnID}` response contains the leg's line.
- Added a test where a signed-in user outside a Co-Op slip's group requests the research player override and does not see the leg's line.
- Updated `ARCHITECTURE.md` to list the full query value set.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
