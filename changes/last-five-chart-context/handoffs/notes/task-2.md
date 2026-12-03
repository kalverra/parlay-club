# Task 2

## Done

- Rendered `LineStr` and `Weather` as compact `text-[9px]` truncated footer lines in both `PlayerChart` and `OppDefenseChart` in `web/templates/partials.html`, omitting them when empty.
- Extended `TestLastFiveChartWeatherAndHistoricalLines` in `internal/web/research_unit_test.go` to render the `research-player` partial and assert the weather and historical line footers appear in HTML.
- Updated `docs/concepts/slips.md` and `docs/reference/routes.md` to document the per-bar historical line and weather context on last-5 and opposing-defense charts.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 1 is complete.

## Commit

Show past game weather and line on last-5 charts

Display historical sportsbook lines and game weather under each bar on the player last-5 and opposing-defense charts so bettors have game-environment context without leaving the research view. When local history is missing, the extra footer lines are omitted cleanly to preserve phone-width layout.
