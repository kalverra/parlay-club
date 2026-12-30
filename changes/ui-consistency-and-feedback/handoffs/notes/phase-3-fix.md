# Phase 3 fix

## Done
- Moved the interaction-feedback state declarations above the ready-state bootstrap so initial `syncPickDockPulse(document)` no longer hits the temporal dead zone.
- Skipped pending-state marking for type-ahead `input`, `keyup`, `keydown`, and `search` triggers so search and filter controls stay tappable while requests run.
- Removed axis-wide `overscroll-behavior: contain` from `.ui-strip`, keeping only horizontal containment, and pinned the compiled CSS expectation to x-only.
- Added `shrink-0` to the inner `w-max` rows inside the signal filters, window filters, and Markets strips so chips scroll instead of shrinking on phones.
- Deferred sheet body cleanup until the close transition ends (with a 220ms fallback) and rewrote `TestTemplatesMarkConfirmPulseTargets` to match opening tags independent of whitespace and attribute order.

## Deviations
None.

## Open issues
None.

## Next-phase notes
Sheet bodies clear on a `transitionend` or 220ms fallback after close so exit animations show real content; keep that cleanup helper for any new modal sheet that empties itself on close. Confirm-pulse template tests now inspect opening tags via regex, so new targets should be added as anchors rather than literal multiline strings.

## Commit
fix(web): harden phase 3 interaction feedback

The feedback layer was aborting on page load and blocking type-ahead controls, while strips and closing sheets changed behavior on phones. These fixes keep the shared interaction lifecycle predictable across all themes and sizes.
