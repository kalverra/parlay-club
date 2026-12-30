# Phase 1: Phase 1: Research data for team trends, matchup pairs, and usage sparklines

## Done

### Task 1: Add head-to-head `EPAMatchupRow` pairings and L5 `TeamFormChart` (margins and game…

- Added `EPAMatchupRow` / `EPAMatchupSide` and `TeamFormChart` / `TeamFormBar` in `internal/research/team_charts.go`, attaching `EPAMatchups` and `FormChart` to `TeamBetContext` in `internal/research/bet.go`.
- Built away/home offense-vs-defense pass/rush pairings with rank, 0-100 bar width (`#1` longest), and tough/neutral/soft tier, plus last-five margin and combined-total bars from `SettledGamesBeforeWeek` and cached `historical_lines` ATS/O-U pills, summaries, and opponent ATS summary.
- Mapped the new data into `TeamBetContextView` (`EPAMatchupRowView`, `EPAMatchupSideView`, `TeamFormChartView`, `TeamFormBarView`) in `internal/web/research.go`.
- Updated `db.Store.SettledGamesBeforeWeek` to select final `HomeScore` / `AwayScore`, and added research tests for normal weeks, spread vs. total defaults, Week 1 fallback, plus a web mapping test.

### Task 2: Populate L5 `Sparkline` values on `UsageTile` in `internal/research/player.go` and…

- Added `Sparkline []float64` to `UsageTile` in `internal/research/player.go`, populated from the last five chronological cached `nflverse_player_weeks` rows for each position-tailored usage metric, with opponent and unknown tiles left nil.
- Added normalized SVG polyline helpers in `internal/web/research.go`: `sparklinePoints` produces compact 48x16 coordinates for non-flat series with at least two points, and `CorrelatedOverlayView` / `CorrelatedOverlayDotView` map each `CorrelatedStat` to 0-100 coordinates at the game-log bar centers with dots and raw display values.
- Added unit tests for chronological L5 slicing, short/missing/flat series, missing weekly values, and the player view mapping (`internal/research/player_test.go`, `internal/web/player_visual_mapping_test.go`), and updated the existing usage tile expectation for the new field.

## Deviations

### Task 1

- The design said `SettledGamesBeforeWeek` already returned final scores, but its query did not select them. Added `home_score` and `away_score` to that read query in `internal/db/historical_lines.go`; no schema change.

### Task 2

- None.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- `TeamBetContextView.FormChart` is nil when fewer than two settled games exist or scores are missing; `TeamBetContextView.EPAMatchups` is nil when neither team has fresh EPA data.
- For `TOTAL` bets (`row.Team` empty), `FormChart` uses the last five settled games involving either current team. Spread, ML, and team-total bets scope to the focus team. `DefaultMode` is `"margin"` for spread/ML and `"total"` for total/team-total.
- Form bar views expose `MarginOutcome`/`TotalOutcome` and `ATSClass`/`ATSOutcome`/`ATSLabel` plus `OUClass`/`OUOutcome`/`OULabel` for the Phase 4 toggles and pills. `MarginPct` is magnitude; direction is in `Margin`.
- `TotalBars` uses combined home + away points as designed, so team-total bets currently compare that combined total against the team-total line; revisit the target if Phase 3 wants per-team scoring totals instead.

### Task 2

- `UsageTileView.SparklinePoints` is empty when the series is missing, shorter than two points, or flat; templates should guard with `{{if .SparklinePoints}}` before rendering the 48x16 SVG.
- `CorrelatedStatView.Overlay` is nil when fewer than two aligned values exist or the values are flat. Present values in `Overlay.Dots` carry `X`, `Y`, and `Display`, while `Overlay.Points` uses the same 0-100 space centered over each game-log bar.
- Sparkline values keep nflverse raw units (percentage fields are fractions like `0.80`); normalization is scale-independent.

## Files touched

- `internal/db/historical_lines.go`
- `internal/research/bet.go`
- `internal/research/charts.go`
- `internal/research/player.go`
- `internal/research/player_test.go`
- `internal/research/team_charts.go`
- `internal/research/team_charts_test.go`
- `internal/web/player_visual_mapping_test.go`
- `internal/web/research.go`
- `internal/web/team_research_mapping_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
