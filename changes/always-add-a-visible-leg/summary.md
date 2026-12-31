---
slug: always-add-a-visible-leg
run: 20261231-194259-always-add-a-visible-leg
outcome: done
generated: 2026-12-31T20:36:40Z
---

# Run summary: always-add-a-visible-leg

## Outcome

- Status: done
- Branch: always-add-a-visible-leg
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 10
- Duration: 50m21s
- Cost: $2.17
- Fresh input tokens: 3282811
- Cache read tokens: 66167048
- Cache write tokens: 0
- Output tokens: 404595

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 13033620 | $1.43 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 56820834 | $0.74 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 24m59s | 50% |
| Worker commands | 7m27s | 15% |
| Worker other | 8s | 0% |
| Gate checks | 2m31s | 5% |
| Review | 12m54s | 26% |
| Other | 2m22s | 5% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 2m16s |
| `go test -short ./...` | test | 3 | 39s |
| `time node scripts/phone-audit.ts > /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/audit-second.log` | other | 2 | 32s |
| `time node scripts/phone-audit.ts > /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/audit-first.log` | other | 2 | 32s |
| `time node scripts/phone-audit.ts > /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/audit-third.log` | other | 2 | 31s |

Duplicate work:

- `go test -short ./...`: 3 runs, 39s; the gate ran `test` 6 times, 1m4s.
## Phases

### Phase 1: Drafts work in every group

Tasks:

- [x] Drop the solo-member gate in `startDraftSlip`, `addDraftLeg`, and `addDraftLegsBatch`, and let the hub's draft entry and "Draft in progress" card serve anyone with a draft. Cover a two-member group end to end, keep the 20-leg cap and kickoff refusals, and prove a shared-group draft stays out of group slip lists, reminders, Live, the Record Book, and share links. Update the draft sections of `docs/concepts/slips.md`, `docs/reference/routes.md`, and the `Draft slip` entry in `GLOSSARY.md`, which currently says a draft is created in a solo group.

Phase totals: 3 checkpoints, 14m16s, $0.61, 25336052 input / 148881 output / 24235894 cache read / 0 cache write tokens

Checkpoints: task-1, phase-1-review-2, phase-1-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 1: Drop the solo-member gate in `startDraftSlip`, `addDraftLeg`, and `addDraftLegsBatch`…

- Removed the solo-group gates from `startDraftSlip`, `addDraftLeg`, and `addDraftLegsBatch`; drafts now create and add in any group while keeping lazy creation, the 20-leg cap, kickoff refusals, and `return` / `open` redirect behavior.
- Opened the group week hub's draft entry (`+ Build a slip`) and `Draft in progress` card to shared groups, with the card still showing only the viewer's own draft.
- Added two-member group coverage for draft start, single and batch adds, redirects, cap, kickoff, hub card ownership, and draft exclusion from group slip lists, reminders, Live, the Record Book, and share links.
- Updated the draft copy in `docs/concepts/slips.md`, `docs/reference/routes.md`, and the `Draft slip` entry in `GLOSSARY.md`.

### Phase review fix

- Let the shared-group header action container shrink (`min-w-0`) so its buttons wrap instead of overflowing at 360px.
- Kept the profit boost shortcut solo-only and rendered `+ New slip` as a compact text link, so the shared-group title, `+ Build a slip`, and `+ New slip` share one row at 360px and 412px.
- Added a shared-group assertion that the boost shortcut is absent and pinned the header container class in the template contract test.
- Browser-checked the shared-group week page at 360 × 800 and 412 × 915: zero horizontal overflow and the first card starts about 116px from the top.
- Updated the Phase 1 handoff next-phase note.

### Phase 2: One reader, the chooser, and bet research

Tasks:

- [x] Add `slips.LoadAddTargets` with its reason codes and tests, and switch `GET /bets/add-sheet` to it: drop the `IsSolo` branch for the shared draft target, keep the empty state built from the reason, and cover a shared group with nothing open and a solo group with an existing draft.
- [x] Switch `GET /build/bet` to the same reader, render one form per target with the draft posting to `/slips/draft/legs` and `return` set to the page, render the reason line when there are no targets, and cover the reported path (Promising Picks row to research on a draft slip, one tap stores the leg and returns). Update the `/build/bet` and `/bets/add-sheet` entries in `docs/reference/routes.md`.

Phase totals: 4 checkpoints, 15m46s, $0.64, 11386144 input / 111104 output / 10579626 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, phase-2-review-2, phase-2-review-3 Review fixes: 2 Integration checks: 0

#### Done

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

### Phase 3: Every visible leg has a way in

Tasks:

- [x] Give every slip-scoped state that renders no add the chooser trigger, keeping its badge or Swap: `Outside rules` cells stop being disabled, Signals rows with no slots left or outside rules open the sheet, and any other no-control state does the same. Cover each state, keep rows within the phone budgets, and use allowlisted `data-track` names.

Phase totals: 3 checkpoints, 19m51s, $0.91, 32469351 input / 140665 output / 31129750 cache read / 0 cache write tokens

Checkpoints: task-4, phase-3-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 4: Give every slip-scoped state that renders no add the chooser trigger, keeping its badge…

- Converted `Outside rules` pick cells from disabled buttons into chooser triggers that keep their badge and `data-outside-rules` marker, while leaving full-slip `Swap` controls unchanged.
- Made Signals rows with no slots left or outside Versus rules open the add chooser with the leg's fields, keeping the outside-rules badge and the direct form whenever the slip has room.
- Made search rows outside Versus rules keep their badge and open the chooser instead of rendering a disabled button; all new triggers use existing allowlisted `data-track` names.
- Taught the add-target reader to skip per-leg Versus slips whose bounds reject the candidate leg when the caller supplies one, wired from bet research and the chooser query.
- Covered each row state, chooser leg fields, draft targets, Versus rejection, and badges in web and reader tests; updated the slips concept doc and Signals route entry.

### Phase review fix

- Guarded the outside-rules pick cell's chooser trigger on `AddSheetURL`; when it is empty, the cell renders as a plain non-interactive element that keeps `data-outside-rules` and the badge.
- Built the search row's chooser URL once above the branch switch and assigned that local wherever the chooser renders.
- Removed the unreachable `AddSheetURL` assignment from `pickRowFromLeg`.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
