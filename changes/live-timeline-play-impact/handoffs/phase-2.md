# Phase 2: Phase 2: Parlay-accurate view models, interactive timeline popovers, and docs

## Done

### Task 2: Update `NotablePlayView` and `gameNotablePlays` in `internal/web/slips.go` to carry…

The worker wrote no notes.

### Task 3: Add the delegated timeline dot popover controller in `web/static/app.js` (and any…

- Added the delegated timeline play popover controller in `web/static/app.js` with desktop `pointerover`/`pointerout` (`pointerType === "mouse"`) and `focusin`/`focusout` previewing, click/tap pin toggling, outside-tap (`pointerdown`) and `Escape` dismissal, `htmx:beforeSwap` cleanup, and horizontal clamping (`clampPlayPopover`) within the game card and viewport.
- Added `[data-play-marker-wrap][data-play-open="true"]` stacking (`z-index: 30`) in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Added static assertions in `internal/web/static_test.go` (`TestAppJSControlsTimelinePlayPopovers`, `TestStaticCSSStacksOpenPlayPopovers`).
- Updated `docs/concepts/slips.md` under Live progress to document parlay-aware dot/row coloring and interactive viewport-clamped play impact popovers.

### Phase review fix

- Removed `overflow-hidden` from the `data-live-game` `<section>` cards in both the slip panel and public share views in `web/templates/partials.html` so upward-opening `[data-play-popover]` cards are not clipped.
- Added an assertion in `TestSlipLivePlayMarkersPopoverAndParlayColors` in `internal/web/slips_test.go` verifying that rendered live game cards on both slip panel and share views omit `overflow-hidden`.
- Verified `generate`, `lint`, and `test` gates pass via `good-vibes verify`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/slips.md`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate reused, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 0
