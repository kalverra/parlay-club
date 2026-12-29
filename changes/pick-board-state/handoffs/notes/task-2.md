## Done

- Added [pick_state.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state.go) with `pickState`, the `pickFields` table, `parsePickState`, `pickEligibleAllowed`, named changes (`With`, `OpenGame`, `Back`, `ForSlate`), and URL builders (`ResultsURL`, `DetailURL`, `PageURL`, `SwapURL`).
- Moved request parsing, slate/window/game cards, detail tabs/groups/teams/sorts, Back links, `Hx-Push-Url` in `pickResults`, `pickSlate` (`ForSlate`), `pickSwap`, and `applyVersusDetailMeta` in [pick.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick.go), [slips.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/slips.go), and [player.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/player.go) to `pickState`.
- Deleted `pickHref`, `pickPushURL`, `detailHref`, `detailPushURL`, `pickBackHref`, `pickBackPushURL`, `swapURL`, `pickQuery`, `pickHideIneligible`, `preserveEligibleParam`, and `setEligibleParam`.
- Updated `pickPageData`, `pickSlateData`, and `pickDetailData` callers in [slips_unit_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/slips_unit_test.go) to pass `pickState`.
- Unskipped `TestPickSearchPushURLKeepsTeamFilter` in [pick_state_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state_test.go) and confirmed `go test -short ./internal/web/...` passes.

## Deviations

Kept the copied filter fields on `PickSwapView` for now, because the design schedules removing them alongside the `#pick-state` fields partial in Phase 2.

## Open issues

- `TestPickGradeViewKeepsEligibleOnLegMutations`, `TestPickHighlightAddKeepsTeamAndGroup`, and `TestPickSwapSheetKeepsTeamFilter` remain skipped in `pick_state_test.go` until Phase 2 adds `#pick-state` and the swap sheet fields partial.

## Next-phase notes

`pickFields` is already ordered as a single slice in `internal/web/pick_state.go`; Phase 2 can add a hidden-field helper looping over it (skipping `fieldQ`) to render `#pick-state` and the swap sheet partial.
