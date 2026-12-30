### Done

- Turned the player Game Log and team recent-form bars into inspectable buttons with accessible inline detail strips (click/tap pins, hover/focus previews, auto-closes on another bar, Escape, outside tap, or HTMX swap) carrying opponent, defense rank, weather, own-line, and correlated values.
- Added correlated-stat SVG polyline and dot overlays over the player Game Log bars, with row buttons toggling `data-overlay-series` groups and `aria-pressed` state.
- Added the team `Margin | Total` and `Matchup | Overall` switches with hidden non-default panels server-side and delegated JS re-initialization on `htmx:afterSwap`.
- Registered all new `data-track` names (`research-bar-inspect`, `research-books-toggle`, `research-epa-view-toggle`, `research-overlay-toggle`, `research-team-chart-toggle`) in `internal/web/engagement.go`, added term-tips for EPA and Actual vs Expected headings, styled active states in `web/tailwind/input.css`, and refreshed `web/static/app.css` via `go generate ./...`.
- Extended `internal/web/research_test.go` to assert the new bar, overlay, toggle, term-tip, and books-disclosure hooks.

### Deviations

- None.

### Open issues

- None.

### Next-phase notes

- None.

### Commit

feat(research): wire research chart interactions

Research charts were static after the layout pass, leaving bar details, correlated trends, and team views hidden behind dense labels. Delegated interactions now expose chart details and toggles without adding a client-side charting dependency.
