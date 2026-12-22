## Done

- Isolated Co-Op Record Book queries in `internal/db/record.go` (`Seasons`, `GradedSeasons`, `SeasonsForGroup`, `GradedSeasonsForGroup`, `GradedSlipsForGroupSeason`, `GradedLegsForGroupSeason`, `VotesForGroupSeason`, `RecordUsersForGroupSeason`) and `internal/db/wagers.go` (`WagersForGroupSeason`) to `s.mode = 'coop'`, and skipped Versus slips inside `internal/replay/replay.go`'s `loadWeekSlips`.
- Added Versus Record Book store queries: `VersusSeasonsForGroup`, `GradedVersusSeasonsForGroup`, `GradedVersusSlipsForGroupSeason`, `GradedVersusLegsForGroupSeason`, `VersusRecordUsersForGroupSeason`, and `VersusWagersForGroupSeason`, reusing shared private query helpers.
- Implemented pure `record.BuildVersus` and `VersusBook` / `VersusMemberRow` / `VersusSlipEntry` / `VersusMemberMatch` / `VersusSeasonReport` in `internal/record/versus.go` using `slips.RankVersus` for crowns, cashes, podiums, flat-unit P/L, per-ticket wager Dollar P/L, newest-first slip entries, and per-member match history while excluding DNS and Co-Op slips.
- Added `record.Service.LoadVersusSeason` in `internal/record/service.go`.
- Added mixed-mode isolation and Versus aggregation tests in `internal/db/record_versus_test.go`, `internal/replay/replay_versus_test.go`, and `internal/record/versus_test.go`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Task 12 can wire `Service.LoadVersusSeason` into `GET /record?mode=versus&season=` and `GET /record/members/{id}?mode=versus&season=`, render the `Co-Op | Versus | Pick-Em` tab toggle using `VersusSeasonReport.Book` and `VersusSeasonReport.MemberMatches(userID)`, and update `docs/concepts/record-book.md` and `docs/reference/routes.md`.
- Note that `VersusSeasonReport.AllSeasons` contains all Versus seasons (open or graded), matching `SeasonReport.AllSeasons`.

## Commit

feat(record): isolate Co-Op and build Versus book

Keep graded Versus slips out of Co-Op Record Book aggregates, replay grades, and slump nudges by filtering those queries to `mode = 'coop'`. Add Versus store queries, pure `record.BuildVersus` standings, and `Service.LoadVersusSeason` so the Versus Record Book tab and member history can rank players against The House cleanly.
