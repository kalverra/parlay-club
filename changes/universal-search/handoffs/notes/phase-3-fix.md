# Phase 3 review fix

## Done

- Replaced the retired search copy in the slate empty state with an active window message that points back to Any time, and added an HTTP test for a window filter that leaves no cards.
- Added a narrowed-category branch to the open-game empty state (naming the active category and pointing to All), updated its test, and noted the window empty state in `docs/concepts/slips.md`.
- Removed the dead `q` hidden input from the pick swap sheet and the no-op `s.Q = ""` clear in `ForSlate` while keeping the retired inputs, suggest route, and `fieldQ` wiring gone.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The pick board now has no inline search wiring; empty states cover the active signal, window, and category filters.

## Commit

fix(search): clear retired pick-search remnants

Removing the inline search left stale empty-state copy and dead form state behind, so the board could blame a search box that no longer exists. The empty states now name the active window or category filter and swap forms carry only live state.
