## Done

- Added pure `internal/pickem/record.go` with `MinDecidedPicks = 6`, `WeekLabel`, and `BuildRecord(season, picks, games, members)` computing group totals, member leaderboard (`Wins`, `Losses`, `Pushes`, `Decided`, `WinPct`, `WeeksPlayed`, `CurrentWinStreak`, `CurrentLossStreak`, `CurrentStreak`, `LongestWin`, `LongestLoss`), weekly breakdowns (`WeeklyRows` newest week first with tied `TopPickers`), and per-member pick history (`MemberHistory` newest week first, picks ordered by game kickoff).
- Filtered out non-graded picks (`PENDING` or invalid results) and picks from other seasons when `season > 0`; fell back to `"Member <id>"` for users missing from `members`.
- Added table-driven and edge-case unit tests in `internal/pickem/record_test.go` covering week labels, empty/filtered inputs, qualification threshold, streak resets on push, out-of-order chronological sorting, weekly top-picker ties and 0-win weeks, and member pick history.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 6 can call `pickem.BuildRecord` directly from `internal/web/record.go` using `Store.PickEmPicksForGroupSeason`, the games from the season's weeks, and group members converted to `pickem.Member`.
- `pickem.WeekLabel` matches `recordWeekLabel` for regular, preseason, and postseason weeks.
