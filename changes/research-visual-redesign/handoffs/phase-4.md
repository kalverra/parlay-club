# Phase 4: Phase 4: Dynamic SVG overlays, bar tap-to-inspect, and term explainers

## Done

### Task 7: Implement bar tap/hover inspection popovers, correlated-stat SVG polyline overlay…

- Turned the player Game Log and team recent-form bars into inspectable buttons with accessible inline detail strips (click/tap pins, hover/focus previews, auto-closes on another bar, Escape, outside tap, or HTMX swap) carrying opponent, defense rank, weather, own-line, and correlated values.
- Added correlated-stat SVG polyline and dot overlays over the player Game Log bars, with row buttons toggling `data-overlay-series` groups and `aria-pressed` state.
- Added the team `Margin | Total` and `Matchup | Overall` switches with hidden non-default panels server-side and delegated JS re-initialization on `htmx:afterSwap`.
- Registered all new `data-track` names (`research-bar-inspect`, `research-books-toggle`, `research-epa-view-toggle`, `research-overlay-toggle`, `research-team-chart-toggle`) in `internal/web/engagement.go`, added term-tips for EPA and Actual vs Expected headings, styled active states in `web/tailwind/input.css`, and refreshed `web/static/app.css` via `go generate ./...`.
- Extended `internal/web/research_test.go` to assert the new bar, overlay, toggle, term-tip, and books-disclosure hooks.

### Phase review fix

- Escape now focuses the active bar before closing the strip, so the `focusin` reopen lands before the close and a hover-opened strip stays closed.
- Added a capture `pointerleave` handler for `[data-bar-detail-strip]` that closes an unpinned hover preview when the pointer leaves the strip, while ignoring movement back into the active bar.
- Rewrote `docs/reference/routes.md` to describe the live `Margin | Total` and `Matchup | Overall` switches, the bar detail strip, and the correlated-row overlay toggles, and clarified that only margin and total bars open the form chart's detail strip while EPA matchup bars are static.
- Removed the dead `data-bar-detail` attribute from the player and team bars and deleted the unreachable fallback branch in `researchBarChips`.

## Deviations

### Task 7

- None.

### Phase review fix

- None.

## Open issues

### Task 7

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 7

- None.

### Phase review fix

- None.

## Files touched

- `docs/reference/routes.md`
- `internal/web/engagement.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-7, phase-4-review-2, phase-4-review-3
- Verify: verify passed: gv-fix changed: docs/reference/routes.md, generate reused, mod reused, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
