## Done

- Added `GET /docs/market-eval` in `internal/web/slips.go` and registered `market-eval` in `internal/web/render.go`.
- Implemented `internal/web/market_eval.go` to read from `eval.SnapshotCache.Get` without scanning the archive and build view models plus precomputed SVG coordinates for hit-chance calibration, Price tag ROI bars, and `A`–`F` Parlay grade ROI bars.
- Created `web/templates/market_eval.html` with phone-first inline SVGs using semantic theme tokens, calibration family breakdown, policy backtests, linter lift table, overlapping-leg variance note, and warming/empty states.
- Added `internal/web/market_eval_test.go` covering warming/empty states, zero-scan warm reads, `safeReturnPath` `← Back` round-trips, `RequireUser` auth redirect, untouched `301` legacy redirects, and semantic-token SVG checks across all three themes; updated `web/static/app.css` via `go generate ./...`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`GET /docs/market-eval` supports `?from=` via `safeReturnPath` and forwards it on the `docsNav` switcher, so Task 5 can link directly to `/docs/market-eval?from=/record`, `/docs/market-eval?from=/me`, and `/docs/market-eval?from=/docs/grading`.
