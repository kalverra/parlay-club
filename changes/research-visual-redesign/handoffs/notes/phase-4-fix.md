# Phase 4 fix note

## Done

- Escape now focuses the active bar before closing the strip, so the `focusin` reopen lands before the close and a hover-opened strip stays closed.
- Added a capture `pointerleave` handler for `[data-bar-detail-strip]` that closes an unpinned hover preview when the pointer leaves the strip, while ignoring movement back into the active bar.
- Rewrote `docs/reference/routes.md` to describe the live `Margin | Total` and `Matchup | Overall` switches, the bar detail strip, and the correlated-row overlay toggles, and clarified that only margin and total bars open the form chart's detail strip while EPA matchup bars are static.
- Removed the dead `data-bar-detail` attribute from the player and team bars and deleted the unreachable fallback branch in `researchBarChips`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

fix(research): tighten research chart interactions

Hover previews should close when the pointer leaves the detail strip, and Escape must not immediately reopen a hover-opened bar through focus. Keep the living routes doc and bar markup in step with the live switches and overlay toggles.
