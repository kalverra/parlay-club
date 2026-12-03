## Done

- Added batch lookup helpers `GamesByIDs`, `GamesForWeeks`, `OddsForGamesMarket`, and `PlayerOddsNames` in `internal/db/games.go` and `internal/db/odds.go`.
- Added `Weather` and `LineStr` to `HitBarView` in `internal/web/research.go`, along with `loadPlayerChartContext` and `loadOppDefenseChartContext` to resolve past `db.Game` weather and stored `odds` lines (preferring the viewer's home book and falling back to median across books) for `buildPlayerChart` and `buildOppDefenseChart`.
- Added unit tests in `internal/db/games_test.go`, `internal/db/odds_test.go`, and `internal/web/research_unit_test.go` covering present weather/lines, home-book vs. median selection, `player_matches` alias matching, and missing history.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`HitBarView` now carries `Weather` and `LineStr` (empty string when missing), ready to be rendered in `web/templates/partials.html` for both `PlayerChart` and `OppDefenseChart`.
