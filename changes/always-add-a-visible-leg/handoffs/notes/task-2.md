## Done

- Added `slips.LoadAddTargets`, `AddTarget`, `AddTargets`, `AddTargetsReason`, and `AddTargetsStore` in `internal/slips/add_targets.go`, ordered requested slip, other open slips in `StepPick`, then the viewer's own draft, with `KickedOff` and `DraftFull` reason codes and no draft writes.
- Added reader tests for ordering, summaries, requested draft dedup, another group's requested slip, another person's draft, ineligible requested slips, kicked-off games including the kickoff instant, full drafts, and the no-draft-created guarantee.
- Switched `GET /bets/add-sheet` to the reader, dropping the solo-only draft branch and rendering shared-group `+ Start a draft` / `+ Add to draft (N picks)` targets from the same ordered list.
- Rebuilt the chooser empty state from the reader's reason, keeping the kicked-off sentence and adding the full-draft sentence, and updated `bet-add-sheet` to render target rows with literal `add-to-slip` / `add-to-draft` track names.
- Added web coverage for a shared group with nothing open, a shared group's private drafts staying per-person, a full draft's reason state, and a solo group with an existing draft.

## Deviations

None.

## Open issues

`/build/bet` still uses `betAddSlips` and `preferBetSlip` until the next task switches it to `LoadAddTargets`; the `/bets/add-sheet` entry in `docs/reference/routes.md` still mentions the old solo draft action until that task's docs update.

## Next-phase notes

- `slips.LoadAddTargets` returns `(AddTargets, error)` and accepts an optional `RequestedSlipID`; requested slips in another group, another person's draft, or non-eligible status are silently skipped, and an eligible requested draft is represented once by the draft target.
- `BetAddTargetView` and `betAddTargetViews` in `internal/web/research.go` already map ordered reader targets to chooser rows; the research page can reuse that mapping and `betAddReasonText` when moving off `BetAddSlipView`.
- The chooser's default form action is the first ordered target, so slip targets stay ahead of the draft and the requested slip stays first.

## Commit

feat(slips): add shared leg add-target reader

The chooser and research page need one ordered answer for where a leg can go, including a viewer's draft in any group. Centralizing eligibility and reason codes keeps both surfaces aligned while draft creation stays lazy and read-only paths leave no slip behind.
