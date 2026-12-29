## Commit

fix(web): close phone-basics final review gaps

Route bug-report connection and timeout errors through the inline error box, replace the leftover text-[11px] class in app.js with text-2xs, and raise remaining lines, prices, and Hit-chance readouts to text-xs. Also extend TestMinimumTextSizeFloor to scan app.js and update slips and routes docs to match data-load-once and the Record bottom tab label.

## Fixes

- `web/static/app.js`: Added `failedTapMessage`, `showBugReportError`, and `handleBugReportFailure` so `#bug-report-form` renders `htmx:sendError` and `htmx:timeout` messages inside `#bug-report-error` (while still ignoring failures when the page is closing and keeping the existing 400/responseError behavior).
- `web/static/app.js`: Replaced the dead `text-[11px]` class on `#tag-explain-tone` with `text-2xs`.
- `web/templates/partials.html`: Raised `bet-preview` book prices and second `Fair` badge, player and opposing-defense chart `O/U` line labels, `SharedLine` values, `pick-market-btn-body` line text, and `slip-compounding-card` Hit-chance values from `text-2xs`/inherited to `text-xs`.
- `web/templates/pickem.html`: Raised Pick-Em spread/total lines (`data-pickem-lines`) and away/home moneyline prices to `text-xs`.
- `internal/web/static_test.go`: Asserted the `#bug-report-form` sendError/timeout wiring in `TestAppJSHandlesFailedTapsAndToastsInSheets` and scanned `static/app.js` in `TestMinimumTextSizeFloor`.
- `docs/reference/routes.md` and `docs/concepts/slips.md`: Replaced `click once` references on Research's `"Why this line?"` disclosure with `data-load-once` retry-on-failure behavior, and updated the bottom bar label in `docs/concepts/slips.md` to `Record`.
- Regenerated `web/static/app.css` via `go generate ./...`.

## Verification

- `go generate ./...`: passed.
- `go test ./internal/web/...`: passed.
- `good-vibes docs lint`: 0 errors (21 pre-existing warnings).
