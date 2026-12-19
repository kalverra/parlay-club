# Task 7

## Done

- Added immediate tap press feedback (`transform: scale(0.98)`, opacity fade on `:active`) for HTMX links and buttons in `web/tailwind/input.css`, plus stable-height `.htmx-request` / `.ui-tap-pending` opacity and shimmer overlay styles for `#pick-body`, `#pick-detail`, and `#pick-slate` using `--accent-soft` with `prefers-reduced-motion` support.
- Regenerated `web/static/app.css` via `good-vibes verify generate` (`go generate ./...`).
- Wired `hx-indicator="#pick-body"` on `/pick/results` controls (search form, window filters, game cards, refresh button, and back-to-games link) and `hx-indicator="#pick-detail"` on `/pick/detail` controls (mobile detail search form, market tabs, team filters, group-by links, and sort links) in `web/templates/partials.html`.
- Added `TestPickBoardWiresHTMXIndicators` in `internal/web/pick_test.go` verifying `/pick/results` and `/pick/detail` controls carry their matching `hx-indicator` attributes; test passed via `go test -short ./internal/web -run TestPickBoardWiresHTMXIndicators`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All planned tasks in `tap-and-endpoint-latency` are implemented. Ready for full verify gate, review, and closeout.

## Commit

feat(ui): add HTMX tap feedback and loading states

Give phone users immediate press feedback and a stable-height shimmer while pick-board HTMX requests are in flight so mobile round trips feel responsive without layout shift.
