## Done

- Added `Embedded bool` to `PlayerResearchView`, set it when mapping player research on `/build/bet`, read `embedded=1` on `/build/players/{espnID}`, and preserved `embedded=1` on market-tab and window-toggle HTMX links.
- Reworked `research-player` so standalone pages keep their header and matchup strip while embedded pages omit both, and promoted the Game Log chart card directly under the header/embed mount point.
- Grouped L5 Hit, Season Hit, Beat own line, L5 Range, Actual vs Expected, and usage tiles into one `Shape & Usage` card below the chart, rendering usage sparkline polylines from `SparklinePoints`; removed the separate `ExpectedVsActual` card from `research_bet.html`.
- Kept the `Why this line is here` drivers disclosure collapsed in `research_bet.html` and kept its existing toggle contract.
- Updated `internal/web/research_test.go` for embedded/standalone layouts, chart-to-shape ordering, Expected vs Actual placement, sparkline rendering, and `embedded=1` round-trips through market/window swaps.

## Deviations

- None.

## Open issues

- `ExpectedVsActual` now also renders inside the Shape & Usage card on standalone `/build/players/{espnID}` pages whenever nflverse expected stats exist; previously it only appeared on `/build/bet`.
- Phase 4 bar-tap inspection and correlated-stat SVG overlay interactions are still unwired; the Game Log bars remain static and correlated stats remain text rows.

## Next-phase notes

- New template hooks: `data-player-embedded` (`"true"`/`"false"`), `data-player-header`, `data-player-matchup`, `data-player-chart-card`, `data-shape-usage`, `data-usage-tile`, `data-usage-sparkline`, and `data-opp-defense-chart`; existing `data-expected-vs-actual` now lives inside `data-shape-usage`.
- Market and window links are generated in `mapPlayerResearchView` and `buildPlayerWindowOptions`; pass the embedded flag through if new query-carrying links are added in Phase 4.
- `CorrelatedStatView.Overlay` and `UsageTileView.SparklinePoints` are mapped and now surfaced in the template; Phase 4 can target the Game Log bars and correlated rows directly without changing data mapping.

## Commit

feat(research): streamline player research layout

The embedded bet page repeated the player header, matchup strip, and Actual vs Expected card, pushing the game log chart below redundant tiles. Making research-player aware of its embedding and grouping shape and usage context after the chart keeps the primary visual above the fold on both routes.
