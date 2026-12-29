# Task 4

## Done

- Added `Window` to `research.PlayerRequest` and `research.PlayerReport` with `NormalizeWindow` defaulting empty or unknown values to `l5`.
- `LoadPlayer` now slices chart bars, game contexts, correlated rows, and per-bar own-line counts to L5, L10, or Season while keeping L5 and season summary stats fixed.
- Threaded `Window` through `BetRequest`/`LoadBet` so `/research/bet?window=` reaches the player report.
- Wired `?window=` in the player partial, full research page/panel, and bet page handlers, and mapped `Window` onto `PlayerResearchView` (market links preserve a non-default window).
- Added `internal/research/window_test.go` plus `TestResearchPlayerWindowQuery` and `TestResearchBetWindowQuery`; verified lint and tests through the gate.

## Deviations

- The design named `Window` on `PlayerRequest`/`PlayerReport` but also required wiring `/research/bet?window=`; added a matching `Window` field to `BetRequest` and forwarded it in `LoadBet`.

## Open issues

- Phase 3 templates must render the L5/L10/Season toggle using `PlayerResearchView.Window`; the player chart heading still says "Last 5 Games" and long windows are not yet horizontally scrollable.
- `L5Median`, `L5Min`, `L5Max`, `L5Hits`, and `SeasonHits` remain L5/season-scoped regardless of the chart window; `OwnLineHits`/`OwnLineTotal` follow the rendered window bars.
- Correlated rows return one value per rendered bar for the active window, while their recent-3/season averages and `ExpectedVsActual` stay season- and L5-scoped.
- Explorer chip/search URLs still do not carry `window`; the toggle is expected to target `/research/players/{espnID}` directly.

## Next-phase notes

- Exported helpers: `research.WindowL5`, `research.WindowL10`, `research.WindowSeason`, and `research.NormalizeWindow`.
- Chart context resolution now takes pre-sliced window games and entries; `PlayerChart.Bars` length is the window size (max 5, max 10, or full season).
- Fallback bar labels for games beyond L5 use `G1`..`G#`, then `L5`..`L2`, `Last` for the most recent bars.
- Market selector links append `&window=` when the active window is not `l5`; default-window HTML links are unchanged.

## Commit

feat(research): add L5/L10/season windows

The research chart can now widen from the last five games to ten or the full season while keeping the L5 and season summary stats fixed. Bet research forwards the same window query to the player report.
