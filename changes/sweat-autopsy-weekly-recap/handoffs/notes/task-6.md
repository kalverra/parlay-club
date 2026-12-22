## Done

- Generalized `shareSlipCardImage` in `web/static/app.js` to read `data-share-target` (defaulting to `#slip-share-card`), `data-share-filename`, `data-share-title`, and `data-share-feedback`.
- Added `resolveShareFeedback` and updated `setShareFeedback` to accept an optional feedback element, checking `data-share-feedback`, then `#slip-share-feedback`, then `#slip-share-dialog [data-share-feedback]`.
- Extended `TestAppJSSharesSlipCardAndLink` in `internal/web/static_test.go` to cover the new share-card attributes and `resolveShareFeedback`.
- Verified syntax with `node --check web/static/app.js` and passed `go test -short -v ./internal/web -run TestAppJSSharesSlipCardAndLink`.

## Deviations

- `resolveShareFeedback` and `setShareFeedback` fall back from `#slip-share-feedback` to `#slip-share-dialog [data-share-feedback]` because the existing share dialog partial uses `data-share-feedback` without an element `id`.

## Open issues

None.

## Next-phase notes

- Task 7 can wire **Share Recap** (`data-share-card-image data-share-target="#recap-share-card" data-share-filename="..." data-share-title="..." data-share-feedback="#recap-share-feedback"`) in `web/templates/recap.html` and **Share Autopsy** (`data-share-target="#slip-autopsy-share-card"`) on settled slip partials.
