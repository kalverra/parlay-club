## Done

- Chart game-line lookup now prefers raw `odds` and falls back to `HistoricalLinesForGamesMarket` for settled games, honoring the viewer's home book via `PreferredLine` in both player and opponent-defense charts.
- Historical line matching allows backfilled rows with an empty team, prefers an exact team match when present, and matches by normalized player name and aliases.
- `HitBar` gains `LinePct` and `BeatOwnLine` (`Value > *Line`), and `buildBarChart` scales per-bar ticks on the same Y-axis as bar heights, including bar lines in the max value.
- `PlayerReport` gains `OwnLineHits` and `OwnLineTotal`, counted across chart bars that have a historical/current game line.
- Added tests covering mixed pruned/unpruned games, DK/FD/consensus line selection, missing-line bars, and zero own-line totals when no bar lines exist.

## Deviations

None.

## Open issues

- `internal/web` views and templates do not yet map or render `LinePct`, `BeatOwnLine`, `OwnLineHits`, or `OwnLineTotal`; Phase 3 must add them to the view structs and templates.
- `BackfillHistoricalLinesFromArchive` still has no lazy/page-load caller (inherited from Task 1).
- Historical line matching relies on normalized player name plus team when present; a historical odds name with no matching alias in `player_matches` will not resolve.

## Next-phase notes

- Use `HitBar.LinePct` for each bar's historical line tick and `BarChart.LinePct` for this week's comparison line; per-bar lines participate in the chart's shared max scale.
- `OwnLineHits`/`OwnLineTotal` currently cover the bars in `PlayerChart` (L5 today). If the `Window` task changes chart bar count, keep or adjust those counts to match the rendered bars.
- `resolveChartPlayerGameLine` and `resolveHistoricalPlayerGameLine` live in `internal/research/charts.go` and are reusable from any future chart line lookup.

## Commit

feat(research): restore historical chart lines

Settled-game lines were pruned before player charts could read them, leaving charts without past closing lines. Charts now fall back to compact historical snapshots, position per-bar line ticks, and count how often a player beat their own line.
