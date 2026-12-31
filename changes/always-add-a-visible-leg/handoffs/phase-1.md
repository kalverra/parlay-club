# Phase 1: Phase 1: Drafts work in every group

## Done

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

## Deviations

### Task 1

The design only opened the hub's draft entry and card to shared groups, not replaced their create-slip path. Shared groups now render `+ New slip` / `+ Start a slip` beside `+ Build a slip` instead of losing `/slips/new`.

### Phase review fix

The profit boost shortcut stays solo-only, matching its documented audience, while shared groups gain the draft entry and keep their create-slip links.

## Open issues

### Task 1

The chooser (`GET /bets/add-sheet`) and its `IsSolo` draft action are still solo-only, as Phase 2 covers switching them to the shared reader. The `/bets/add-sheet` route and docs lines still describe that solo action until Phase 2 updates them.

## Next-phase notes

### Task 1

- The shared draft target can now rely on `POST /slips/draft/legs` working in any group with the existing cap and kickoff rules.
- `home.go` now loads the viewer's draft card and sets `DraftHref` for any group with an upcoming week; `BoostDraftHref` stays solo-only. Shared groups show `+ Build a slip` alongside a compact `+ New slip` link in the header and `+ Start a slip` in the quiet state.
- Existing shared-group test `TestDraftBatchRejectsMultiplayerGroup` became `TestDraftBatchWorksInSharedGroup`.

### Phase review fix

- The shared-group header actions fit on one phone row without sideways scroll at 360px.
- `BoostDraftHref` is solo-only; shared groups still receive `DraftHref`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/db/draft_slips_test.go`
- `internal/web/draft_slips_test.go`
- `internal/web/home.go`
- `internal/web/slips.go`
- `internal/web/starter_bases_build_test.go`
- `internal/web/template_components_test.go`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-1, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, changed: docs/concepts/slips.md, generate 600ms, mod 0s, lint 9.9s, test 10.5s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
