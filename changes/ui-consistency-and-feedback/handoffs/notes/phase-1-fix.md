# Phase 1 fix

## Done
- Moved the `prefers-reduced-motion` block after the HTMX tap rules and added `a[hx-get]` / `button[hx-*]` selectors so reduced motion disables their transition and active transform.
- Wired `syncStripOverflow` into `htmx:oobAfterSwap`, `htmx:afterSettle`, and a capture-phase `toggle` listener for `<details>`, and skipped zero-width strips so hidden strips are not marked early.
- Added `TestAppJSSyncsOverflowingStrips` to pin the load, swap, out-of-band swap, and disclosure paths plus setting and clearing `data-strip-scrollable`.

## Deviations
None.

## Open issues
None.

## Next-phase notes
Strips rendered by out-of-band swaps or revealed inside disclosures now get re-measured automatically. Reduced-motion overrides cover HTMX-tagged controls as well as `.ui-btn` and `.ui-chip`.

## Commit
fix(web): complete reduced-motion and strip sync

Keep motion off for HTMX-tagged controls and make overflow fades track swaps, out-of-band updates, and disclosure opens.
