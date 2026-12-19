# Phase 4: Phase 4: Immediate HTMX tap feedback and stable-height loading states

## Done

### Task 7: Add `.htmx-request` loading-state styles (subtle shimmer/opacity preserving container…

- Added immediate tap press feedback (`transform: scale(0.98)`, opacity fade on `:active`) for HTMX links and buttons in `web/tailwind/input.css`, plus stable-height `.htmx-request` / `.ui-tap-pending` opacity and shimmer overlay styles for `#pick-body`, `#pick-detail`, and `#pick-slate` using `--accent-soft` with `prefers-reduced-motion` support.
- Regenerated `web/static/app.css` via `good-vibes verify generate` (`go generate ./...`).
- Wired `hx-indicator="#pick-body"` on `/pick/results` controls (search form, window filters, game cards, refresh button, and back-to-games link) and `hx-indicator="#pick-detail"` on `/pick/detail` controls (mobile detail search form, market tabs, team filters, group-by links, and sort links) in `web/templates/partials.html`.
- Added `TestPickBoardWiresHTMXIndicators` in `internal/web/pick_test.go` verifying `/pick/results` and `/pick/detail` controls carry their matching `hx-indicator` attributes; test passed via `go test -short ./internal/web -run TestPickBoardWiresHTMXIndicators`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 7

All planned tasks in `tap-and-endpoint-latency` are implemented. Ready for full verify gate, review, and closeout.

## Files touched

- `internal/web/pick_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7
- Verify: verify passed: generate 400ms, mod 0s, lint changed: internal/web/pick_test.go, test 3.2s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
