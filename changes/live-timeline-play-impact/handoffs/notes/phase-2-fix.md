## Done

- Removed `overflow-hidden` from the `data-live-game` `<section>` cards in both the slip panel and public share views in `web/templates/partials.html` so upward-opening `[data-play-popover]` cards are not clipped.
- Added an assertion in `TestSlipLivePlayMarkersPopoverAndParlayColors` in `internal/web/slips_test.go` verifying that rendered live game cards on both slip panel and share views omit `overflow-hidden`.
- Verified `generate`, `lint`, and `test` gates pass via `good-vibes verify`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): prevent live game cards from clipping play popovers

Upward-opening timeline play popovers sit inside live game cards that previously set overflow-hidden, cutting off the top of opened popovers on both slip and share views. Removing overflow-hidden from those card containers keeps the full popover visible.
