# Phase 3: Phase 3: Market-wide eval page, inline SVG charts, and cross-page links

## Done

### Task 4: Implement `GET /docs/market-eval` (`internal/web/market_eval.go` and…

- Added `GET /docs/market-eval` in `internal/web/slips.go` and registered `market-eval` in `internal/web/render.go`.
- Implemented `internal/web/market_eval.go` to read from `eval.SnapshotCache.Get` without scanning the archive and build view models plus precomputed SVG coordinates for hit-chance calibration, Price tag ROI bars, and `A`–`F` Parlay grade ROI bars.
- Created `web/templates/market_eval.html` with phone-first inline SVGs using semantic theme tokens, calibration family breakdown, policy backtests, linter lift table, overlapping-leg variance note, and warming/empty states.
- Added `internal/web/market_eval_test.go` covering warming/empty states, zero-scan warm reads, `safeReturnPath` `← Back` round-trips, `RequireUser` auth redirect, untouched `301` legacy redirects, and semantic-token SVG checks across all three themes; updated `web/static/app.css` via `go generate ./...`.

### Task 5: Add subtle `?from=` links to `/docs/market-eval` from the Record Book (**How the grades…

- Added a "Scoped to This group" footer link to `/docs/market-eval?from=/record` inside the Record Book's "How the grades held up" section (`web/templates/record.html`).
- Added compact deep-dive cards linking to `/docs/market-eval?from=/me` on Profile (`web/templates/profile.html`) and `/docs/market-eval?from=/docs/grading` on Grading & Rules (`web/templates/analyzer_guide.html`), and regenerated `web/static/app.css`.
- Added handler tests in `internal/web/record_test.go` and `internal/web/market_eval_test.go` verifying link rendering and `← Back` round-trips for `/record`, `/me`, and `/docs/grading`.
- Updated `docs/concepts/docs-hub.md`, `docs/concepts/record-book.md`, and `docs/reference/routes.md` to document `GET /docs/market-eval` and the group-scoped cross-page links.

## Deviations

### Task 5

The task named `web/templates/docs_grading.html`, which does not exist; added the Grading & Rules link to `web/templates/analyzer_guide.html`, which serves both `/docs/grading` and `/analyzer/guide`.

## Open issues

None.

## Next-phase notes

### Task 4

`GET /docs/market-eval` supports `?from=` via `safeReturnPath` and forwards it on the `docsNav` switcher, so Task 5 can link directly to `/docs/market-eval?from=/record`, `/docs/market-eval?from=/me`, and `/docs/market-eval?from=/docs/grading`.

## Files touched

- `docs/concepts/docs-hub.md`
- `docs/concepts/record-book.md`
- `docs/reference/routes.md`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `internal/web/record_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/templates/analyzer_guide.html`
- `web/templates/market_eval.html`
- `web/templates/profile.html`
- `web/templates/record.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix changed: docs/concepts/docs-hub.md, docs/reference/routes.md, generate reused, changed: web/static/app.css, lint reused, test 500ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
