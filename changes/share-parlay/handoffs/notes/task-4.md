# Task 4

## Done

- Wired `[data-share-open]`, `[data-close-share-sheet]`, backdrop clicks, `[data-share-copy-link]`, and `[data-share-card-image]` in `web/static/app.js` to open/close `#slip-share-dialog` and update `[data-share-feedback]`.
- Added `shareSlipLink` to share the absolute `/s/<token>` perma-link via `navigator.share` with `copyText` clipboard fallback.
- Added `shareSlipCardImage` to capture `#slip-share-card` at 2x scale as a PNG via `loadHtml2Canvas()` and share it via `navigator.share({ files })` (when `navigator.canShare` accepts it) or download it via `downloadBlob`.
- Added `TestAppJSSharesSlipCardAndLink` in `internal/web/static_test.go` to verify the share-sheet, `loadHtml2Canvas()`, PNG export, `navigator.share`, download, and clipboard references in `web/static/app.js`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `openShareSheet` pre-warms `loadHtml2Canvas()` when `#slip-share-dialog` opens so tapping `[data-share-card-image]` has the library ready sooner.
- Both `shareSlipLink` and `shareSlipCardImage` treat `AbortError` from `navigator.share` as a user dismissal rather than an error, and fall back to clipboard copy or PNG download on unsupported browsers or non-abort errors.

## Commit

Wire slip share sheet and PNG card capture

Group members need a one-tap way to share either a read-only slip link or a rendered PNG card across mobile and desktop browsers. Using `navigator.share` when available with clipboard and file-download fallbacks keeps sharing reliable everywhere.
