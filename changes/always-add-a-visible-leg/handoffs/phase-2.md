# Phase 2: Phase 2: One reader, the chooser, and bet research

## Done

### Task 2: Add `slips.LoadAddTargets` with its reason codes and tests, and switch…

- Added `slips.LoadAddTargets`, `AddTarget`, `AddTargets`, `AddTargetsReason`, and `AddTargetsStore` in `internal/slips/add_targets.go`, ordered requested slip, other open slips in `StepPick`, then the viewer's own draft, with `KickedOff` and `DraftFull` reason codes and no draft writes.
- Added reader tests for ordering, summaries, requested draft dedup, another group's requested slip, another person's draft, ineligible requested slips, kicked-off games including the kickoff instant, full drafts, and the no-draft-created guarantee.
- Switched `GET /bets/add-sheet` to the reader, dropping the solo-only draft branch and rendering shared-group `+ Start a draft` / `+ Add to draft (N picks)` targets from the same ordered list.
- Rebuilt the chooser empty state from the reader's reason, keeping the kicked-off sentence and adding the full-draft sentence, and updated `bet-add-sheet` to render target rows with literal `add-to-slip` / `add-to-draft` track names.
- Added web coverage for a shared group with nothing open, a shared group's private drafts staying per-person, a full draft's reason state, and a solo group with an existing draft.

### Task 3: Switch `GET /build/bet` to the same reader, render one form per target with the draft…

- Switched `GET /build/bet` from `betAddSlips` / `preferBetSlip` to `slips.LoadAddTargets`, rendering one form per ordered add target with the requested `?slip_id=` first when eligible, other open slips in `StepPick` next, and the viewer's own draft last.
- Rendered the draft target's form posting to `/slips/draft/legs` with `return` set to the research page, and the plain reason line (`data-bet-add-reason`) when no target fits; removed `BetAddSlipView` and the old slip-only helpers.
- Added web coverage for the reported draft-slip path (one tap stores the leg on the draft and returns to the same research URL), no draft created by reading research, ordered targets with requested-slip and requested-draft dedup, kickoff 404 without draft creation, and the full-draft reason line.
- Updated the `/build/bet` and `/bets/add-sheet` entries and research prose in `docs/reference/routes.md`.

### Phase review fix

- Removed the write-only `BetResearchView.AddReason` field and its assignment, leaving `AddReasonText` as the research page's single reason representation.
- Kept the research add-target error path answering 500 through `AddTargetsError`, `BetAddTargetView` branching on `IsDraft` alone, and the missing-requested-slip reader test.
- Reworded the shared chooser/research helper comments to name both surfaces.

## Deviations

None.

## Open issues

### Task 2

`/build/bet` still uses `betAddSlips` and `preferBetSlip` until the next task switches it to `LoadAddTargets`; the `/bets/add-sheet` entry in `docs/reference/routes.md` still mentions the old solo draft action until that task's docs update.

### Task 3

`docs/reference/routes.md` is now at 959 of its 960-line budget; the next task that edits this reference may need to tighten prose or raise its line budget.

## Next-phase notes

### Task 2

- `slips.LoadAddTargets` returns `(AddTargets, error)` and accepts an optional `RequestedSlipID`; requested slips in another group, another person's draft, or non-eligible status are silently skipped, and an eligible requested draft is represented once by the draft target.
- `BetAddTargetView` and `betAddTargetViews` in `internal/web/research.go` already map ordered reader targets to chooser rows; the research page can reuse that mapping and `betAddReasonText` when moving off `BetAddSlipView`.
- The chooser's default form action is the first ordered target, so slip targets stay ahead of the draft and the requested slip stays first.

### Task 3

- `BetResearchView` now carries `AddTargets []BetAddTargetView`, `AddReason slips.AddTargetsReason`, and `AddReasonText string`, shared with the chooser's `BetAddTargetView` and `betAddReasonText`.
- The research template renders each target as its own form (`action`, `formaction`, and `hx-post` all set to the target's `PostURL`) with `from=research`, `quick=1`, and `return` set to the page URL; slip targets track as `add-to-slip` and the draft target as `add-to-draft`.
- An add-target load error on the research page is logged and falls back to the default reason sentence; the chooser still returns 500 on the same error.

### Phase review fix

- `BetResearchView` carries `AddReasonText` only; the chooser's `BetAddSheetView` still carries `Reason` and `ReasonText`.
- A failed `LoadAddTargets` read on bet research makes `renderBet` answer 500 with no add block, matching the chooser.

## Files touched

- `docs/reference/routes.md`
- `internal/slips/add_targets.go`
- `internal/slips/add_targets_test.go`
- `internal/web/draft_slips_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
