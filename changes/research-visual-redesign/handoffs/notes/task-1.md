## Done

- Added `EPAMatchupRow` / `EPAMatchupSide` and `TeamFormChart` / `TeamFormBar` in `internal/research/team_charts.go`, attaching `EPAMatchups` and `FormChart` to `TeamBetContext` in `internal/research/bet.go`.
- Built away/home offense-vs-defense pass/rush pairings with rank, 0-100 bar width (`#1` longest), and tough/neutral/soft tier, plus last-five margin and combined-total bars from `SettledGamesBeforeWeek` and cached `historical_lines` ATS/O-U pills, summaries, and opponent ATS summary.
- Mapped the new data into `TeamBetContextView` (`EPAMatchupRowView`, `EPAMatchupSideView`, `TeamFormChartView`, `TeamFormBarView`) in `internal/web/research.go`.
- Updated `db.Store.SettledGamesBeforeWeek` to select final `HomeScore` / `AwayScore`, and added research tests for normal weeks, spread vs. total defaults, Week 1 fallback, plus a web mapping test.

## Deviations

- The design said `SettledGamesBeforeWeek` already returned final scores, but its query did not select them. Added `home_score` and `away_score` to that read query in `internal/db/historical_lines.go`; no schema change.

## Open issues

- None.

## Next-phase notes

- `TeamBetContextView.FormChart` is nil when fewer than two settled games exist or scores are missing; `TeamBetContextView.EPAMatchups` is nil when neither team has fresh EPA data.
- For `TOTAL` bets (`row.Team` empty), `FormChart` uses the last five settled games involving either current team. Spread, ML, and team-total bets scope to the focus team. `DefaultMode` is `"margin"` for spread/ML and `"total"` for total/team-total.
- Form bar views expose `MarginOutcome`/`TotalOutcome` and `ATSClass`/`ATSOutcome`/`ATSLabel` plus `OUClass`/`OUOutcome`/`OULabel` for the Phase 4 toggles and pills. `MarginPct` is magnitude; direction is in `Margin`.
- `TotalBars` uses combined home + away points as designed, so team-total bets currently compare that combined total against the team-total line; revisit the target if Phase 3 wants per-team scoring totals instead.

## Commit

feat(research): add team EPA pairs and form charts

Team research pages and inline previews need head-to-head EPA pairings and a recent margin/total visual from cached data before the layout redesign can move the chart above the fold. The settled-games read now includes final scores so the chart needs no extra sync or schema work.
