# Phase 3: Phase 3: Reusable share-card capture for Autopsy and Weekly Recap

## Done

### Task 6: Generalize `[data-share-card-image]` in `web/static/app.js` to accept…

- Generalized `shareSlipCardImage` in `web/static/app.js` to read `data-share-target` (defaulting to `#slip-share-card`), `data-share-filename`, `data-share-title`, and `data-share-feedback`.
- Added `resolveShareFeedback` and updated `setShareFeedback` to accept an optional feedback element, checking `data-share-feedback`, then `#slip-share-feedback`, then `#slip-share-dialog [data-share-feedback]`.
- Extended `TestAppJSSharesSlipCardAndLink` in `internal/web/static_test.go` to cover the new share-card attributes and `resolveShareFeedback`.
- Verified syntax with `node --check web/static/app.js` and passed `go test -short -v ./internal/web -run TestAppJSSharesSlipCardAndLink`.

### Task 7: Add `#recap-share-card` with **Share Recap** on `web/templates/recap.html` and…

- Added `#recap-share-card` with club header (`Group · Week N Recap` and `Sunday Parlay Club`), **Share Recap** button (`data-share-card-image`, `data-share-target="#recap-share-card"`, `data-share-filename="recap-week-{{.WeekID}}.png"`, `data-share-feedback="#recap-share-feedback"`), and `#recap-share-feedback` in `web/templates/recap.html`.
- Extracted `slip-autopsy-body` and wrapped authenticated settled slip autopsies in `#slip-autopsy-share-card` with a **Share Autopsy** button (`data-share-target="#slip-autopsy-share-card"`, `data-share-filename="autopsy-slip-{{.SlipID}}.png"`, `data-share-feedback="#slip-autopsy-share-feedback"`) and `#slip-autopsy-share-feedback` in `web/templates/partials.html`, keeping `InShare` embeds compact without nested capture controls.
- Added handler assertions in `internal/web/recap_test.go` and `internal/web/share_test.go` verifying both `#recap-share-card` and `#slip-autopsy-share-card` exclude personal wagers, forms, `/manage` links, mutation controls, and capture buttons.
- Documented **Share Autopsy** and **Share Recap** in `docs/concepts/slips.md` and `docs/concepts/record-book.md` and trimmed `docs/concepts/record-book.md` back within its 250-line concept doc budget.

## Deviations

### Task 6

- `resolveShareFeedback` and `setShareFeedback` fall back from `#slip-share-feedback` to `#slip-share-dialog [data-share-feedback]` because the existing share dialog partial uses `data-share-feedback` without an element `id`.

## Open issues

None.

## Next-phase notes

### Task 6

- Task 7 can wire **Share Recap** (`data-share-card-image data-share-target="#recap-share-card" data-share-filename="..." data-share-title="..." data-share-feedback="#recap-share-feedback"`) in `web/templates/recap.html` and **Share Autopsy** (`data-share-target="#slip-autopsy-share-card"`) on settled slip partials.

### Task 7

All Phase 3 tasks are complete.

## Files touched

- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `internal/web/recap_test.go`
- `internal/web/share_test.go`
- `internal/web/static_test.go`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/recap.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: gv-fix changed: docs/concepts/record-book.md, generate 900ms, mod 0s, lint changed: internal/web/share_test.go, test 3.5s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
