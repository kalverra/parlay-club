# Task 3

## Done

- Added `ShareURL` to `SlipView` in `internal/web/slips.go`, populated in `slipPageData` via `Store.EnsureSlipShareToken` as `/s/<token>`.
- Added the **Share** button (`data-share-open`, `data-share-url`, `aria-controls="slip-share-dialog"`) to both the Live and normal slip headers in `web/templates/partials.html`.
- Added `slip-share-dialog` (`<dialog id="slip-share-dialog">`) with link-copy and screenshot actions plus `#slip-share-card` wrapping `slip-share-view`, and rendered it in `web/templates/slip.html`.
- Adjusted `slip-share-view` and `web/templates/share.html` so embedding `slip-share-view` inside `#slip-share-card` does not duplicate `slip-leg-*` DOM IDs or live-panel test attributes.
- Added `TestAuthenticatedSlipShareUI` in `internal/web/share_test.go` covering Open, Live, and Settled states on `GET /slips/{id}`.

## Deviations

- Moved `data-live-mode` from `slip-share-view` to `web/templates/share.html` and omitted `id="slip-leg-{{.ID}}"`, `data-game-progress`, `data-leg-live-progress`, `data-owner-badge`, and `data-leg-chances` from `slip-share-view` so reusing `slip-share-view` inside `#slip-share-card` on `GET /slips/{id}` avoids duplicate DOM IDs and keeps existing `slips_test.go` element-count assertions accurate.

## Open issues

None.

## Next-phase notes

- `#slip-share-dialog` exposes `data-share-open` on the header **Share** buttons, `data-close-share-sheet` on the close button, `data-share-copy-link` (with `data-share-url`) for copying/sharing the link, `data-share-card-image` (with `data-share-filename="slip-<id>.png"`) for `loadHtml2Canvas()` capture of `#slip-share-card`, and `[data-share-feedback]` for status messages.

## Commit

Add slip share button, dialog sheet, and share card

Users need a one-tap way to open the share sheet from any slip header and
preview or capture a clean read-only card without an extra round trip to mint
the share link.
