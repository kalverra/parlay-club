# Phase 1: Phase 1: Resolve and render past game weather and line on last-5 charts

## Done

### Task 1: Add `Weather` and `LineStr` to `HitBarView` in `internal/web/research.go`, add a batch lookup helper in `internal/db` / `internal/web/research.go` to resolve past `db.Game` weather and stored `odds` lines for both `buildPlayerChart` and `buildOppDefenseChart`, and add unit tests covering present and missing history.

- Added batch lookup helpers `GamesByIDs`, `GamesForWeeks`, `OddsForGamesMarket`, and `PlayerOddsNames` in `internal/db/games.go` and `internal/db/odds.go`.
- Added `Weather` and `LineStr` to `HitBarView` in `internal/web/research.go`, along with `loadPlayerChartContext` and `loadOppDefenseChartContext` to resolve past `db.Game` weather and stored `odds` lines (preferring the viewer's home book and falling back to median across books) for `buildPlayerChart` and `buildOppDefenseChart`.
- Added unit tests in `internal/db/games_test.go`, `internal/db/odds_test.go`, and `internal/web/research_unit_test.go` covering present weather/lines, home-book vs. median selection, `player_matches` alias matching, and missing history.

### Task 2: Render `Weather` and `LineStr` compactly in the `PlayerChart` and `OppDefenseChart` bar footers in `web/templates/partials.html`, and update `docs/` board-and-research documentation for the enriched chart context.

- Rendered `LineStr` and `Weather` as compact `text-[9px]` truncated footer lines in both `PlayerChart` and `OppDefenseChart` in `web/templates/partials.html`, omitting them when empty.
- Extended `TestLastFiveChartWeatherAndHistoricalLines` in `internal/web/research_unit_test.go` to render the `research-player` partial and assert the weather and historical line footers appear in HTML.
- Updated `docs/concepts/slips.md` and `docs/reference/routes.md` to document the per-bar historical line and weather context on last-5 and opposing-defense charts.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`HitBarView` now carries `Weather` and `LineStr` (empty string when missing), ready to be rendered in `web/templates/partials.html` for both `PlayerChart` and `OppDefenseChart`.

### Task 2

Phase 1 is complete.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/db/games.go`
- `internal/db/games_test.go`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/web/research.go`
- `internal/web/research_unit_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, lint 2.9s, test 2.9s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
