# Phase 5: Phase 5: Versus Record Book and member history

## Done

### Task 11: Isolate Co-Op Record Book queries (`mode = 'coop'`) in `internal/db/record.go`…

- Isolated Co-Op Record Book queries in `internal/db/record.go` (`Seasons`, `GradedSeasons`, `SeasonsForGroup`, `GradedSeasonsForGroup`, `GradedSlipsForGroupSeason`, `GradedLegsForGroupSeason`, `VotesForGroupSeason`, `RecordUsersForGroupSeason`) and `internal/db/wagers.go` (`WagersForGroupSeason`) to `s.mode = 'coop'`, and skipped Versus slips inside `internal/replay/replay.go`'s `loadWeekSlips`.
- Added Versus Record Book store queries: `VersusSeasonsForGroup`, `GradedVersusSeasonsForGroup`, `GradedVersusSlipsForGroupSeason`, `GradedVersusLegsForGroupSeason`, `VersusRecordUsersForGroupSeason`, and `VersusWagersForGroupSeason`, reusing shared private query helpers.
- Implemented pure `record.BuildVersus` and `VersusBook` / `VersusMemberRow` / `VersusSlipEntry` / `VersusMemberMatch` / `VersusSeasonReport` in `internal/record/versus.go` using `slips.RankVersus` for crowns, cashes, podiums, flat-unit P/L, per-ticket wager Dollar P/L, newest-first slip entries, and per-member match history while excluding DNS and Co-Op slips.
- Added `record.Service.LoadVersusSeason` in `internal/record/service.go`.
- Added mixed-mode isolation and Versus aggregation tests in `internal/db/record_versus_test.go`, `internal/replay/replay_versus_test.go`, and `internal/record/versus_test.go`.

### Task 12: Add the `Co-Op | Versus | Pick-Em` toggle (`?mode=versus`) to…

- Extended `internal/web/record.go` with `recordModeVersus`, Versus Record Book view models (`VersusRecordView`, `VersusRecordMemberView`, `VersusRecordSlipView`, `VersusRecordPodiumPillView`, `VersusMemberMatchView`, `VersusMemberLegView`), and `?mode=versus` handling in `recordBook` and `recordMember` via `record.Service.LoadVersusSeason`.
- Updated `web/templates/record.html` with the `Co-Op | Versus | Pick-Em` mode toggle, group vs. House summary cards, phone/desktop Versus leaderboard (Crowns, Cashes, Podiums, Matches, Legs, Units P/L, Dollar P/L), and newest-first graded Versus slip list with winner and podium pills.
- Updated `web/templates/record_member.html` with the `Co-Op | Versus | Pick-Em` mode toggle and per-member Versus summary and newest-first match history (rank, Beat The House / Lost to House / Push pills, combined and hit odds, and leg rows).
- Added handler tests `TestRecordBookVersusEmptyStateAndInvalidSeason` and `TestRecordBookVersusToggleIsolationAndMemberHistory` in `internal/web/record_test.go`.
- Updated `docs/concepts/record-book.md` and `docs/reference/routes.md` to document the `Co-Op | Versus | Pick-Em` toggle and `?mode=versus` views.

## Deviations

### Task 11

- None.

## Open issues

### Task 11

- None.

## Next-phase notes

### Task 11

- Task 12 can wire `Service.LoadVersusSeason` into `GET /record?mode=versus&season=` and `GET /record/members/{id}?mode=versus&season=`, render the `Co-Op | Versus | Pick-Em` tab toggle using `VersusSeasonReport.Book` and `VersusSeasonReport.MemberMatches(userID)`, and update `docs/concepts/record-book.md` and `docs/reference/routes.md`.
- Note that `VersusSeasonReport.AllSeasons` contains all Versus seasons (open or graded), matching `SeasonReport.AllSeasons`.

### Task 12

All planned tasks in Phase 5 are complete.

## Files touched

- `docs/concepts/record-book.md`
- `docs/reference/routes.md`
- `internal/db/record.go`
- `internal/db/record_versus_test.go`
- `internal/db/wagers.go`
- `internal/record/service.go`
- `internal/record/versus.go`
- `internal/record/versus_test.go`
- `internal/replay/replay.go`
- `internal/replay/replay_versus_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `web/static/app.css`
- `web/templates/record.html`
- `web/templates/record_member.html`

## Run log

- Mode: 
- Checkpoints: task-11, task-12
- Verify: verify passed: gv-fix changed: docs/concepts/record-book.md, generate changed: web/static/app.css, mod 0s, lint changed: internal/web/record_test.go, test 3.8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
