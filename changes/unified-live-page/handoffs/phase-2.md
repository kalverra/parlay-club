# Phase 2: Phase 2: Unified Live page, Versus & chart support, bottom nav, and docs

## Done

### Task 3: Add `TabLive` (`Live` -> `/live`) to `internal/web/page.go` (updating…

- Added `TabLive` (`Live` -> `/live`) to `navTabs` in `internal/web/page.go`, updated `internal/web/page_test.go` for the 6-tab bar, and tightened the bottom-bar link classes in `web/templates/layout.html` so six tabs stay single-line at 375px.
- Added optional `SlipID` prefixing to `score:`, `clock:`, and `situation:` `data-live-key` attributes in `live-game-header` inside `web/templates/partials.html`.
- Implemented `GET /live`, `GET /live/panel`, and `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go` and `internal/web/render.go`), using `ActiveSlipsForUser`, batched legs/games/snapshots, `slips.IsVersusRevealed`, `buildVersusBoard`, `slipLiveView`, `slipChartView`, `buildLiveGames`, and `Stream.ServeMany` with `ContinuousLive: true`.
- Added `web/templates/live.html` and the `live-panel` partial in `web/templates/partials.html` covering Co-Op/Single-Player live cards (with Hit chance chart and sparklines), revealed Versus cards (House-anchored leaderboard + viewer's own live games / DNS note), upcoming locked and pre-reveal Versus cards, and empty state.
- Added `-race` handler and privacy tests in `internal/web/live_test.go` and updated `internal/web/render_test.go`'s minimal template fixture to include `live.html`.

### Task 4: Update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`…

- Updated `docs/concepts/live-updates.md` with the `/live/events` overview diagram, `ServeMany` behavior (deduplicated topics, empty `live-state` + `bye`, continuous live window with live-to-idle wind-down), `/live` client wiring, and slip-scoped `data-live-key` headers, trimming redundant code spans to stay under the concept span budget.
- Updated `docs/concepts/groups.md` to document `/live` as the cross-group view scoped via `group_members` (`ActiveSlipsForUser`) and note that opening a slip switches `pc_group`.
- Updated `docs/concepts/slips.md` to add the cross-group Live page summary covering Co-Op, Single-Player, revealed Versus (House-anchored leaderboard plus viewer's own live games or DNS fallback), and upcoming locked/pre-reveal cards.
- Updated `docs/reference/routes.md` with `GET /live`, `GET /live/panel`, `GET /live/events`, the six-tab bottom bar, and the continuous live-state/bye SSE contract.
- Verified `good-vibes docs lint` passes with 0 errors.

## Deviations

### Task 3

`live-panel` is defined in `web/templates/partials.html` (rather than `web/templates/live.html`) because `Renderer.RenderPartial` parses only `avatar.html`, `media.html`, and the single file mapped in `partialFiles`, and `live-panel` reuses shared live partials from `partials.html`.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` to document `/live`, `/live/panel`, `/live/events`, and the continuous live stream with live-to-idle wind-down.

### Task 4

All tasks in the design are complete. Manual 375px phone-viewport verification of the six-tab bottom bar and multi-slip chart overlay toggles remains recommended before closing.

## Files touched

- `docs/concepts/groups.md`
- `docs/concepts/live-updates.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/live.go`
- `internal/web/live_test.go`
- `internal/web/page.go`
- `internal/web/page_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/routes.go`
- `web/static/app.css`
- `web/templates/layout.html`
- `web/templates/live.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 100ms, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
