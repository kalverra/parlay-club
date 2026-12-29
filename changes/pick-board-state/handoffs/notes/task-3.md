## Done

- Added `PickHiddenField` and `(pickState).HiddenFields()` in [pick_state.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state.go), looping over `pickFields` and skipping `fieldQ`.
- Added `StateFields` to `PickSlateView` and `PickDetailView` (syncing `body.Slate.StateFields` from the resolved detail state in `pickPageData`), and replaced the copied filter fields on `PickSwapView` with `State`, `StateFields`, and `From` in [pick.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick.go).
- Defined `pick-state-fields` and `pick-state` in [partials.html](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/web/templates/partials.html), replaced the six hidden inputs in `#pick-slate` and four OOB inputs in `#pick-detail` with `#pick-state`, pointed all eleven `hx-include` lists at `#pick-state, #pick-q` (or `#pick-state` alone on the in-game search form), and rendered `pick-state-fields` inside the swap sheet form.
- Unskipped the three remaining reset tests in [pick_state_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state_test.go), updated `submitForm` to send `GET`/`DELETE` values as query parameters (matching HTMX 2.0), updated old hidden-input assertions in [pick_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_test.go), and added `TestPickTemplatesUseSharedInclude`, `TestPickActionsPreserveFullState`, and `TestPickStateRoundTrip` in [pick_state_internal_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/internal/web/pick_state_internal_test.go).
- Updated the pick board sections in [routes.md](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/docs/reference/routes.md) and [slips.md](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/pick-board-state/docs/concepts/slips.md) to document `#pick-state`, `#pick-state, #pick-q`, and the updated back-link contract.

## Deviations

- Kept `linkState.GroupBy = state.GroupBy` in `pickDetailView` (instead of overwriting with `model.GroupBy`) and omitted `.With(fieldGroup, data.Body.GroupBy)` in `pickResults` so links and `Hx-Push-Url` stay clean when `group` was not explicitly set.
- Kept a hidden `q` input inside `pick-swap`'s form alongside `pick-state-fields` so the swap sheet preserves `q` both in-page and when submitted standalone.

## Open issues

None.

## Next-phase notes

Phase 2 is complete. The binary gate runs the full check suite next; the sandbox manual check at 375px can follow before closeout.
