## Done

- Switched `GET /build/bet` from `betAddSlips` / `preferBetSlip` to `slips.LoadAddTargets`, rendering one form per ordered add target with the requested `?slip_id=` first when eligible, other open slips in `StepPick` next, and the viewer's own draft last.
- Rendered the draft target's form posting to `/slips/draft/legs` with `return` set to the research page, and the plain reason line (`data-bet-add-reason`) when no target fits; removed `BetAddSlipView` and the old slip-only helpers.
- Added web coverage for the reported draft-slip path (one tap stores the leg on the draft and returns to the same research URL), no draft created by reading research, ordered targets with requested-slip and requested-draft dedup, kickoff 404 without draft creation, and the full-draft reason line.
- Updated the `/build/bet` and `/bets/add-sheet` entries and research prose in `docs/reference/routes.md`.

## Deviations

None.

## Open issues

`docs/reference/routes.md` is now at 959 of its 960-line budget; the next task that edits this reference may need to tighten prose or raise its line budget.

## Next-phase notes

- `BetResearchView` now carries `AddTargets []BetAddTargetView`, `AddReason slips.AddTargetsReason`, and `AddReasonText string`, shared with the chooser's `BetAddTargetView` and `betAddReasonText`.
- The research template renders each target as its own form (`action`, `formaction`, and `hx-post` all set to the target's `PostURL`) with `from=research`, `quick=1`, and `return` set to the page URL; slip targets track as `add-to-slip` and the draft target as `add-to-draft`.
- An add-target load error on the research page is logged and falls back to the default reason sentence; the chooser still returns 500 on the same error.

## Commit

feat(web): use add-target reader on bet research

The bet research page and chooser need to agree on where a leg can go, including a private draft in any shared group. Sharing the ordered reader, draft form, and reason line removes the last slip-only research path and keeps one-tap adds returning to the same bet.
