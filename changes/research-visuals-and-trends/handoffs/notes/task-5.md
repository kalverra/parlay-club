## Done

- Upgraded `research-player` in `web/templates/partials.html` with an L5 hit-dot strip, Season hit progress bar, "Beat own line" pill, and a shared-scale horizontal range bullet bar for L5 range, median, season mean, and target line.
- Added the L5/L10/Season window toggle, dynamic chart heading, per-bar historical line ticks with `vs <line>` labels, and aligned market-mapped correlated trend rows under the bars; L10/Season charts scroll horizontally with a fixed minimum column width.
- Added view mapping in `internal/web/research.go` for window options, hit dots, range bullet positions, chart scroll sizing, per-bar own-line fields, and correlated stat/trend presentation.
- Registered `research-window-toggle` in `internal/web/engagement.go` and regenerated `web/static/app.css`.
- Added handler/template coverage for the new visual primitives, historical line ticks, correlated trend rows, window toggle links, and long-window scrolling.

## Deviations

- Registered only `research-window-toggle` now. `research-why-toggle` is not used by any template until Task 6, and `TestTemplatesMarkEveryButtonAndSavingControl` requires every allowlisted tap name to appear in a template, so Task 6 must register `research-why-toggle` when it adds the collapsible "Why this line is here" control.

## Open issues

- Window toggle links target `/research/players/{id}` like the existing market tabs, so on `/research/bet` they HTMX-swap the player partial without preserving the bet page URL or reload window. Task 6 should decide whether the bet page needs its own window links.
- Position-tailored static `UsageTiles` still render below the visual summary; correlated trend rows now carry the game-by-game usage detail.

## Next-phase notes

- Task 6 can render expected-vs-actual from `PlayerReport.ExpectedVsActual` (not yet mapped in `PlayerResearchView`) and reuse `LineBar` styling for 1–32 EPA spectrum bars in `research_bet.html`.
- New `PlayerResearchView` fields: `WindowOptions`, `HitDots`, `SeasonHitPct`, `BeatOwnLineHits`, `BeatOwnLineTotal`, `BeatOwnLineRate`, `RangeBullet`, `CorrelatedStats`, `ChartScrollable`, `ChartMinWidthPx`.
- `HitBarView` now carries `LineValue`, `LinePct`, `HasOwnLine`, and `BeatOwnLine`; `mapBarChartView` still keeps `LineStr` for compatibility.

## Commit

feat(research): render visual player chart

The player sheet now leads with compact hit dots and a range bullet instead of text tiles, and shows each past game's closing line and correlated usage trends directly under the bars. This makes the research page readable at phone width while exposing the historical line and trend data already loaded from cache.
