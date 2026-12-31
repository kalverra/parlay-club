## Done

- Kept `+ New slip` in the shared-group header beside `+ Build a slip`.
- Kept `+ Start a slip` in the shared-group quiet state beside `+ Build a slip`.
- Extended `TestWeekPageShowsBuildSlipAndResumeDraftCard` to assert both shared-group `/slips/new` entries and the quiet state.
- Updated the quiet-state sentence in `docs/concepts/slips.md` and the Phase 1 handoff deviations and next-phase note.

## Deviations

The design asked for the hub's draft entry and card to serve shared groups, not for that entry to replace shared-group slip creation. Shared groups now keep `+ New slip` / `+ Start a slip` beside `+ Build a slip`.

## Open issues

None.

## Next-phase notes

- The shared-group hub gives the viewer both draft entry and one-off create-slip links.
- `week.html` uses `IsSolo` to decide whether the extra create-slip buttons render.

## Commit

fix(web): keep shared-group new slip entry

Shared groups should gain the draft entry without losing the one-off create-slip path. Rendering both entries keeps drafts reachable while preserving shared-group slip creation.
