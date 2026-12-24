# Phase 1: Phase 1: Close the leak and add the view

## Done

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

## Deviations

None.

## Open issues

### Task 1

- `ViewStore` currently contains only `GamesForWeek`; Task 2 should extend it with the methods the `Picks`/`View` loaders need.

### Task 2

- `LoadView` currently loads members after legs and games; `LoadViews` still reads members one slip at a time because storage has no batch member query.

## Next-phase notes

### Task 1

- `LegVisible` returns true early for non-Versus slips, non-open Versus slips, wrong-slip legs (false), and an open Versus owner's own leg without loading games. Only a non-owner on an open Versus slip queries week games.
- The new web test uses `newVersusLobbyFixture` and its injected clock; the same fixture pattern should work for the Task 4 route walk.

### Task 2

- `Picks.WeekGames` holds every week game, `Picks.Games` holds the slip-scoped subset, and both are nil when the chosen `GameLoad` skipped games.
- `GamesWithLegs` matches the pick detail's current condition: Versus always, Co-Op only when open with legs. `GamesForReveal` loads only for an open Versus slip; `GamesNever` leaves an open Versus slip hidden with only the viewer's own legs visible.
- `View.Members` embeds `db.SlipMember` and adds `LegCount` and `EntryValid`, computed from raw legs inside the package so opponent legs never leave it. `View.Next` and `View.LiveMode` use one `now` and the same loaded games.
- `LiveMode` keeps the original signature, including `hasUser`, and the signed-out locked fallback reads the first member's step.

## Files touched

- `internal/slips/versus.go`
- `internal/slips/view.go`
- `internal/slips/view_test.go`
- `internal/web/export.go`
- `internal/web/live.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `internal/web/versus_leg_privacy_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint 10.2s, test 6.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
