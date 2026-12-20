# Phase 3: Phase 3: Pick-Em season tracking in the Record Book

## Done

### Task 5: Implement pure `pickem.BuildRecord` in `internal/pickem` computing group totals, member…

- Added pure `internal/pickem/record.go` with `MinDecidedPicks = 6`, `WeekLabel`, and `BuildRecord(season, picks, games, members)` computing group totals, member leaderboard (`Wins`, `Losses`, `Pushes`, `Decided`, `WinPct`, `WeeksPlayed`, `CurrentWinStreak`, `CurrentLossStreak`, `CurrentStreak`, `LongestWin`, `LongestLoss`), weekly breakdowns (`WeeklyRows` newest week first with tied `TopPickers`), and per-member pick history (`MemberHistory` newest week first, picks ordered by game kickoff).
- Filtered out non-graded picks (`PENDING` or invalid results) and picks from other seasons when `season > 0`; fell back to `"Member <id>"` for users missing from `members`.
- Added table-driven and edge-case unit tests in `internal/pickem/record_test.go` covering week labels, empty/filtered inputs, qualification threshold, streak resets on push, out-of-order chronological sorting, weekly top-picker ties and 0-win weeks, and member pick history.

### Task 6: Add a **Parlays | Pick-Em** toggle (`?mode=pickem`) to `GET /record` and…

- Added `?mode=pickem` support to `GET /record` and `GET /record/members/{id}` in `internal/web/record.go`, backed by `pickem.BuildRecord`, `Store.PickEmSeasonsForGroup`, `Store.PickEmPicksForGroupSeason`, `Store.GamesByIDs`, `Store.Members`, and fallback `Store.UserByID` for former members.
- Added the **Parlays | Pick-Em** segmented mode toggle (`data-record-mode-toggle`) and mode-preserving season selector to `web/templates/record.html` and `web/templates/record_member.html`, with phone-first cards, desktop tables, weekly breakdown rows, and member Pick-Em pick history with logos, scores, and result pills.
- Added a **Standings** link from `/pickem` to `/record?mode=pickem` in `web/templates/pickem.html`.
- Added handler tests in `internal/web/record_test.go` covering empty state, invalid season 400, Pick-Em standings/weekly breakdown, parlay Record Book isolation, zero metered odds calls, member pick history, and non-member 404, plus a link check in `internal/web/pickem_test.go`.
- Updated `docs/concepts/record-book.md` to document Pick-Em mode and its isolation from parlay stats.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 5

- Task 6 can call `pickem.BuildRecord` directly from `internal/web/record.go` using `Store.PickEmPicksForGroupSeason`, the games from the season's weeks, and group members converted to `pickem.Member`.
- `pickem.WeekLabel` matches `recordWeekLabel` for regular, preseason, and postseason weeks.

### Task 6

- Phase 4 can add the opt-in **"Build parlay slip"** dialog on `/pickem` and `POST /pickem/to-slip` in `internal/web/pickem.go`, updating `docs/concepts/pick-em.md` and `docs/reference/routes.md`.

## Files touched

- `docs/concepts/record-book.md`
- `internal/pickem/record.go`
- `internal/pickem/record_test.go`
- `internal/web/pickem_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `web/templates/pickem.html`
- `web/templates/record.html`
- `web/templates/record_member.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix reused, changed: docs/concepts/record-book.md, generate 400ms, mod 0s, lint reused, changed: internal/web/record.go, internal/web/record_test.go, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
