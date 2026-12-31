## Done

- Let the shared-group header action container shrink (`min-w-0`) so its buttons wrap instead of overflowing at 360px.
- Kept the profit boost shortcut solo-only and rendered `+ New slip` as a compact text link, so the shared-group title, `+ Build a slip`, and `+ New slip` share one row at 360px and 412px.
- Added a shared-group assertion that the boost shortcut is absent and pinned the header container class in the template contract test.
- Browser-checked the shared-group week page at 360 × 800 and 412 × 915: zero horizontal overflow and the first card starts about 116px from the top.
- Updated the Phase 1 handoff next-phase note.

## Deviations

The profit boost shortcut stays solo-only, matching its documented audience, while shared groups gain the draft entry and keep their create-slip links.

## Open issues

None.

## Next-phase notes

- The shared-group header actions fit on one phone row without sideways scroll at 360px.
- `BoostDraftHref` is solo-only; shared groups still receive `DraftHref`.

## Commit

fix(web): fit shared week header on phones

Shared groups need both draft and create-slip actions without sideways scroll at the 360px floor. A shrinkable header, compact new-slip link, and solo-only boost shortcut keep the first card inside the phone budget.
