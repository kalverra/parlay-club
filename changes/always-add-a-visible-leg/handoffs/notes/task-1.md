## Done

- Removed the solo-group gates from `startDraftSlip`, `addDraftLeg`, and `addDraftLegsBatch`; drafts now create and add in any group while keeping lazy creation, the 20-leg cap, kickoff refusals, and `return` / `open` redirect behavior.
- Opened the group week hub's draft entry (`+ Build a slip`) and `Draft in progress` card to shared groups, with the card still showing only the viewer's own draft.
- Added two-member group coverage for draft start, single and batch adds, redirects, cap, kickoff, hub card ownership, and draft exclusion from group slip lists, reminders, Live, the Record Book, and share links.
- Updated the draft copy in `docs/concepts/slips.md`, `docs/reference/routes.md`, and the `Draft slip` entry in `GLOSSARY.md`.

## Deviations

The design only opened the hub's draft entry and card to shared groups, not replaced their create-slip path. Shared groups now render `+ New slip` / `+ Start a slip` beside `+ Build a slip` instead of losing `/slips/new`.

## Open issues

The chooser (`GET /bets/add-sheet`) and its `IsSolo` draft action are still solo-only, as Phase 2 covers switching them to the shared reader. The `/bets/add-sheet` route and docs lines still describe that solo action until Phase 2 updates them.

## Next-phase notes

- The shared draft target can now rely on `POST /slips/draft/legs` working in any group with the existing cap and kickoff rules.
- `home.go` now loads the viewer's draft card and sets `DraftHref` for any group with an upcoming week; `BoostDraftHref` stays solo-only. Shared groups show `+ Build a slip` alongside a compact `+ New slip` link in the header and `+ Start a slip` in the quiet state.
- Existing shared-group test `TestDraftBatchRejectsMultiplayerGroup` became `TestDraftBatchWorksInSharedGroup`.
