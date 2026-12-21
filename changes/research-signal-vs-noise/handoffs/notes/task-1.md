## Done

- Added `EWMA *PlayerEWMAUsage` to `analyzer.PlayerStats` in `internal/analyzer/analyzer.go` and populated it in `loadSignals` (`internal/analyzer/signals.go`) from the already-loaded `ordered` `nflverse_player_weeks` rows.
- Added `lineContextSignalVsNoise(bet board.Row, signals analyzer.PlayerStats) (LineContextView, bool)` in `internal/web/research.go` covering `PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, and `ANYTIME_TD`, with `CPOE` appended on QB passing markets when non-zero.
- Added fail-soft guards (`EWMA != nil`, `GamesPlayed >= 3`, `exp > 0`, and unsupported markets returning `false`) and neutral copy (`Tone: ""`, `Label: "Signal vs. noise"`) using `±0.15` relative thresholds for yardage/receptions and `±0.35` absolute thresholds for TDs.
- Added `TestLineContextSignalVsNoise` in `internal/web/research_unit_test.go` covering every supported market, `CPOE` with/without, hot/cold/in-line thresholds, fail-soft cases, and unsupported markets.

## Deviations

- The design prose stated `analyzer.PlayerStats` already carried `EWMA` populated by `loadSignals`, but `PlayerStats` only had `Position`, `Games`, and `Usage`. Added `EWMA *PlayerEWMAUsage` to `analyzer.PlayerStats` and computed `BuildPlayerEWMAUsage(ordered)` in `loadSignals` using the rows already fetched in that loop, with no extra queries.

## Open issues

- None. `golangci-lint run ./internal/analyzer/... ./internal/web/...` reported 0 issues and targeted `go test -short` checks passed.

## Next-phase notes

- Task 2 can call `lineContextSignalVsNoise(bet, signals)` directly inside `buildBetLineStory` (right after `lineContextRoleAndUsage` for player markets) because `loadSignals` now populates `PlayerStats.EWMA`.
- Raise the driver cap (or omit healthy-status `Injury` when >5 drivers are present) so `Signal vs. noise` does not crowd out `Matchup` or `Weather`.
- Add handler tests in `internal/web/research_test.go` and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

## Commit

feat(research): add signal vs noise driver helper

Expose recency-weighted expected opportunity and CPOE on PlayerStats and add a pure helper that turns them into a neutral Signal vs. noise row. This prepares bet research to counter small-sample L5 recency bias without extra queries or grading changes.
