## Done

- Added `TabLive` (`Live` -> `/live`) to `navTabs` in `internal/web/page.go`, updated `internal/web/page_test.go` for the 6-tab bar, and tightened the bottom-bar link classes in `web/templates/layout.html` so six tabs stay single-line at 375px.
- Added optional `SlipID` prefixing to `score:`, `clock:`, and `situation:` `data-live-key` attributes in `live-game-header` inside `web/templates/partials.html`.
- Implemented `GET /live`, `GET /live/panel`, and `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go` and `internal/web/render.go`), using `ActiveSlipsForUser`, batched legs/games/snapshots, `slips.IsVersusRevealed`, `buildVersusBoard`, `slipLiveView`, `slipChartView`, `buildLiveGames`, and `Stream.ServeMany` with `ContinuousLive: true`.
- Added `web/templates/live.html` and the `live-panel` partial in `web/templates/partials.html` covering Co-Op/Single-Player live cards (with Hit chance chart and sparklines), revealed Versus cards (House-anchored leaderboard + viewer's own live games / DNS note), upcoming locked and pre-reveal Versus cards, and empty state.
- Added `-race` handler and privacy tests in `internal/web/live_test.go` and updated `internal/web/render_test.go`'s minimal template fixture to include `live.html`.

## Deviations

`live-panel` is defined in `web/templates/partials.html` (rather than `web/templates/live.html`) because `Renderer.RenderPartial` parses only `avatar.html`, `media.html`, and the single file mapped in `partialFiles`, and `live-panel` reuses shared live partials from `partials.html`.

## Open issues

None.

## Next-phase notes

Task 4 can update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` to document `/live`, `/live/panel`, `/live/events`, and the continuous live stream with live-to-idle wind-down.

## Commit

feat(web): add unified cross-group live page

Let signed-in users watch every live and upcoming slip across all their groups from one bottom-bar destination over a single continuous SSE stream, while preserving group-membership and Versus pre-reveal privacy boundaries.
