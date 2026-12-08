## Done

- Added `internal/progress/situation.go` with `Situation`, `normalizeTeamAbbrev` (including ESPN aliases `HST`, `WSH`, `LAR`, `JAC`, `BLT`, `CLV`, `ARZ`), `parseSituation` (`& Goal`, `& Inches`, midfield `50`, and spot-only fallbacks), `expectedPoints`, and `effectiveRemainingFraction`.
- Added unit tests in `internal/progress/situation_test.go` covering situation parsing, EP monotonicity and 4th-down FG/punt behavior, and Q4 clock-bleed curves.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`Situation.Possession` is normalized via `normalizeTeamAbbrev`; callers in `progress.go` and `props.go` should compare against `normalizeTeamAbbrev(game.HomeTeam)` / `normalizeTeamAbbrev(game.AwayTeam)` rather than raw `game.HomeTeam` / `game.AwayTeam` in case a game row uses an ESPN alias. Also note that `minLiveRemFrac` (0.005) floors `effectiveRemainingFraction` in very late Q4 (e.g., `Q4 1:10` multi-score or `Q4 0:40` one-score).
