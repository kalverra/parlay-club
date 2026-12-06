# Task 3: Delegated timeline dot popover controller, CSS stacking, static tests, and docs

## Done

- Added the delegated timeline play popover controller in `web/static/app.js` with desktop `pointerover`/`pointerout` (`pointerType === "mouse"`) and `focusin`/`focusout` previewing, click/tap pin toggling, outside-tap (`pointerdown`) and `Escape` dismissal, `htmx:beforeSwap` cleanup, and horizontal clamping (`clampPlayPopover`) within the game card and viewport.
- Added `[data-play-marker-wrap][data-play-open="true"]` stacking (`z-index: 30`) in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Added static assertions in `internal/web/static_test.go` (`TestAppJSControlsTimelinePlayPopovers`, `TestStaticCSSStacksOpenPlayPopovers`).
- Updated `docs/concepts/slips.md` under Live progress to document parlay-aware dot/row coloring and interactive viewport-clamped play impact popovers.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(web): add interactive timeline play popover controller

Make live timeline play dots inspectable on desktop hover/focus and phone tap without clipping near card edges. Delegated listeners keep popovers working across HTMX live refreshes.
