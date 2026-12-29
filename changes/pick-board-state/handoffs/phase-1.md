# Phase 1: Phase 1: One state type

## Done

### Task 1: Write failing tests for the four resets named in the proposal. If one does not fail…

- Added [pick_state_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state_test.go) with tests for all four resets named in `proposal.md`.
- Added an HTMX form helper (`findForm`, `findFormWithField`, `findHighlightForm`, `collectIncludeValues`, `submitForm`) that resolves both single `<input id="...">` selectors and container `<div id="...">` blocks such as `#pick-state`.
- Fixed the `add` and `swap` subtests in `TestPickGradeViewKeepsEligibleOnLegMutations` to match `from=detail` (instead of picking up the highlight form's `from=pick`).
- Confirmed all four tests fail on current code:
  - `TestPickGradeViewKeepsEligibleOnLegMutations` (`add`, `swap`, `remove`): grade-view mutation forms do not submit `eligible=1`, so responses drop "Showing eligible only" and re-show `data-outside-rules`.
  - `TestPickHighlightAddKeepsTeamAndGroup`: the highlight add form's `hx-include` omits `#pick-tf` and `#pick-group`.
  - `TestPickSwapSheetKeepsTeamFilter`: the swap sheet form omits `name="tf"`, so submitting loses `tf=BUF`.
  - `TestPickSearchPushURLKeepsTeamFilter`: `pickResults` omits `Team` when building `Hx-Push-Url`, dropping `tf=BUF`.
- Added `t.Skip` to each of the four confirmed-failing tests so the `go test -short ./...` verify gate passes without starting Task 2 or Phase 2.

### Task 2: Add `pickState` with its field table and named changes, and move request parsing…

- Added [pick_state.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state.go) with `pickState`, the `pickFields` table, `parsePickState`, `pickEligibleAllowed`, named changes (`With`, `OpenGame`, `Back`, `ForSlate`), and URL builders (`ResultsURL`, `DetailURL`, `PageURL`, `SwapURL`).
- Moved request parsing, slate/window/game cards, detail tabs/groups/teams/sorts, Back links, `Hx-Push-Url` in `pickResults`, `pickSlate` (`ForSlate`), `pickSwap`, and `applyVersusDetailMeta` in [pick.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick.go), [slips.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/slips.go), and [player.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/player.go) to `pickState`.
- Deleted `pickHref`, `pickPushURL`, `detailHref`, `detailPushURL`, `pickBackHref`, `pickBackPushURL`, `swapURL`, `pickQuery`, `pickHideIneligible`, `preserveEligibleParam`, and `setEligibleParam`.
- Updated `pickPageData`, `pickSlateData`, and `pickDetailData` callers in [slips_unit_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/slips_unit_test.go) to pass `pickState`.
- Unskipped `TestPickSearchPushURLKeepsTeamFilter` in [pick_state_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state_test.go) and confirmed `go test -short ./internal/web/...` passes.

## Deviations

### Task 1

The binary gate runs `go test -short ./...` and requires a pass after Task 1, while Task 1 asks for failing tests. After confirming all four tests fail for the exact bugs named in the proposal, I marked each with `t.Skip` pointing to the task/phase that fixes it.

### Task 2

Kept the copied filter fields on `PickSwapView` for now, because the design schedules removing them alongside the `#pick-state` fields partial in Phase 2.

## Open issues

### Task 1

- Remove `t.Skip` from `TestPickSearchPushURLKeepsTeamFilter` in Task 2 when `pickState` fixes `Hx-Push-Url`.
- Remove `t.Skip` from `TestPickGradeViewKeepsEligibleOnLegMutations`, `TestPickHighlightAddKeepsTeamAndGroup`, and `TestPickSwapSheetKeepsTeamFilter` in Phase 2 when `#pick-state` and the swap sheet fields partial land.

### Task 2

- `TestPickGradeViewKeepsEligibleOnLegMutations`, `TestPickHighlightAddKeepsTeamAndGroup`, and `TestPickSwapSheetKeepsTeamFilter` remain skipped in `pick_state_test.go` until Phase 2 adds `#pick-state` and the swap sheet fields partial.

## Next-phase notes

### Task 1

Because `collectIncludeValues` gathers all `<input>` elements inside container `#id` selectors, the Task 1 tests do not depend on the old individual hidden input IDs and will pass unchanged once `pickState` (Task 2) and `#pick-state` (Phase 2) are in place.

### Task 2

`pickFields` is already ordered as a single slice in `internal/web/pick_state.go`; Phase 2 can add a hidden-field helper looping over it (skipping `fieldQ`) to render `#pick-state` and the swap sheet partial.

## Files touched

- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_test.go`
- `internal/web/player.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint reused, test 6.1s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 3
