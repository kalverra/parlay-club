# Phase 1: Phase 1: Surface Signal vs. Noise driver in bet research

## Done

### Task 1: Add `lineContextSignalVsNoise` in `internal/web/research.go` covering yardage…

- Added `EWMA *PlayerEWMAUsage` to `analyzer.PlayerStats` in `internal/analyzer/analyzer.go` and populated it in `loadSignals` (`internal/analyzer/signals.go`) from the already-loaded `ordered` `nflverse_player_weeks` rows.
- Added `lineContextSignalVsNoise(bet board.Row, signals analyzer.PlayerStats) (LineContextView, bool)` in `internal/web/research.go` covering `PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, and `ANYTIME_TD`, with `CPOE` appended on QB passing markets when non-zero.
- Added fail-soft guards (`EWMA != nil`, `GamesPlayed >= 3`, `exp > 0`, and unsupported markets returning `false`) and neutral copy (`Tone: ""`, `Label: "Signal vs. noise"`) using `±0.15` relative thresholds for yardage/receptions and `±0.35` absolute thresholds for TDs.
- Added `TestLineContextSignalVsNoise` in `internal/web/research_unit_test.go` covering every supported market, `CPOE` with/without, hot/cold/in-line thresholds, fail-soft cases, and unsupported markets.

### Task 2: Wire `lineContextSignalVsNoise` into `buildBetLineStory` so both…

- Wired `lineContextSignalVsNoise(bet, signals)` into `buildBetLineStory` in `internal/web/research.go` right after `lineContextRoleAndUsage` for player markets so both `GET /research/bet/preview` and `GET /research/bet` emit the neutral **Signal vs. noise** driver.
- Omitted healthy-status `Injury report` rows (`"No designation"`) when `len(drivers) > 5` and raised the driver cap from 5 to 6 so `Signal vs. noise` never crowds out `Matchup rank` or `Weather` on outdoor games.
- Added `TestResearchBetAndPreviewSignalVsNoise` in `internal/web/research_test.go` covering missing `nflverse` data, 3+ weeks with `FFOpportunity` and `CPOE` on both preview and detail endpoints, healthy injury omission, injured 6-driver preservation, and zero badges added to `/research` explorer cards.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to document the **Signal vs. noise** driver within both docs' line budgets (`good-vibes docs lint`: 0 errors).

## Deviations

### Task 1

- The design prose stated `analyzer.PlayerStats` already carried `EWMA` populated by `loadSignals`, but `PlayerStats` only had `Position`, `Games`, and `Usage`. Added `EWMA *PlayerEWMAUsage` to `analyzer.PlayerStats` and computed `BuildPlayerEWMAUsage(ordered)` in `loadSignals` using the rows already fetched in that loop, with no extra queries.

## Open issues

### Task 1

- None. `golangci-lint run ./internal/analyzer/... ./internal/web/...` reported 0 issues and targeted `go test -short` checks passed.

### Task 2

None. Targeted `go test -short ./internal/web -run "TestResearchBet|TestLineContext"` and `good-vibes docs lint` pass with zero errors.

## Next-phase notes

### Task 1

- Task 2 can call `lineContextSignalVsNoise(bet, signals)` directly inside `buildBetLineStory` (right after `lineContextRoleAndUsage` for player markets) because `loadSignals` now populates `PlayerStats.EWMA`.
- Raise the driver cap (or omit healthy-status `Injury` when >5 drivers are present) so `Signal vs. noise` does not crowd out `Matchup` or `Weather`.
- Add handler tests in `internal/web/research_test.go` and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

### Task 2

All tasks in Phase 1 are complete. Ready for full verification checks.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/signals.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/research_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 6s, test 2.4s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
