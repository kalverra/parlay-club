# Phase 1 fix

## Done
- Gated `.ui-strip` edge fades behind `[data-strip-scrollable]`, with `app.js` marking overflowing strips on load, swaps, and resize.
- Extended the `prefers-reduced-motion` block to disable transitions and active transforms for `.ui-btn`, `.ui-chip`, and `.ui-segmented` children.
- Dropped the ad-hoc `shadow-sm` from the boost-bar `.ui-card` so Almanac elevation stays consistent.
- Made compiled-CSS assertions in `web/embed_test.go` whitespace-insensitive and limited them to selectors and token names; replaced the order-dependent theme regex with per-theme consumed-token checks.
- Updated the boost-bar contrast test to assert `.ui-card` without `shadow-sm`.

## Deviations
None.

## Open issues
None.

## Next-phase notes
`.ui-strip` now relies on `syncStripOverflow` in `web/static/app.js` to add `data-strip-scrollable`; any new strip rendered later should be inside a swap target or re-synced so its fade cue appears.

## Commit
fix(web): tighten shared UI primitives

Keep non-scrolling strips crisp, honor reduced motion on the new controls, and stop the CSS tests from pinning minifier output.
