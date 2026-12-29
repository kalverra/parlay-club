## Commit

fix(live): wire leg research, scope groups, sort Versus

Wire the lazy Research disclosure into the single-slip live view and non-share Versus board rows so every live leg offers inline stats. Give the outer live slip card and nested leg research disclosure distinct Tailwind named groups (rebuilding `app.css`) so open slips no longer rotate closed leg chevrons. Sort Versus slips by the viewer's own `LiveHitProb` instead of the combined all-member probability, and document the new live UX and jersey numbers in `docs/concepts/slips.md` within its line and span budget.

## Changes

- `web/templates/partials.html`: Added `{{template "live-leg-research-disclosure" $leg}}` inside `{{range .Slip.LiveGames}}` (`slip-panel`) and non-share `versus-board` live/fallback leg rows. Renamed Tailwind group classes to `group/live-slip` (`group-open/live-slip:rotate-180`) and `group/leg-research` (`group-open/leg-research:rotate-180`).
- `web/static/app.css`: Rebuilt via `go generate ./...`.
- `internal/web/modes.go`: Exposed `LiveHitProb float64` on `VersusStandingView` from `row.LiveHitProb`.
- `internal/web/live.go`: Used `row.LiveHitProb` as `viewerProb` for Versus slips in `buildLiveSlipCard`.
- `internal/web/live_test.go`: Added assertion that `GET /slips/{id}` in live mode renders `data-live-leg-research` for linked non-`OTHER` legs, and added `TestLiveVersusSortUsesViewerHitProb`.
- `docs/concepts/slips.md`: Updated `## Legs` (`#NN` jersey numbers beneath portraits and team-logo fallbacks) and `## Live progress` (collapsible `<details>` cards, sort order, summary strip, Alive only toggle, `app.js` swap persistence, WON-leg dimming, and lazy `"Research ▾"` disclosure), staying at 825 lines and within the code-span budget.

## Verification

- `go generate ./...` — rebuilt `web/static/app.css`.
- `good-vibes docs lint` — 0 errors (22 pre-existing warnings).
- `go test -race ./internal/web -run 'TestLive|TestEngagement|TestVersus'` — PASS.
