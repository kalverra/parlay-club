## Done

- Extended `espn.PassingStats`, `espn.RushingStats`, and `espn.ReceivingStats`, and added `espn.DefensiveStats` on `espn.PlayerBoxStats` in `internal/ingest/espn/boxscore.go`.
- Updated `applyStatGroup` / `applyBoxKey` to pass the lowercased group name, parse `completions/passingAttempts` via `parseSlashPair`, scope `interceptions` to `passing` only, parse `longRushing`, `receivingTargets`, and `longReception`, and scope `sacks` (`float64`), `soloTackles`, and `totalTackles` to `defensive`.
- Extended `internal/ingest/espn/gamelog.go` to emit `PASS_COMP`, `PASS_ATT`, `PASS_INT` (passing-scoped), `PASS_RUSH_YDS` (when passing yards exist), `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, and `XP_MADE`.
- Updated `docs/reference/data-sources.md` with the expanded box-score fields and game-log market series.
- Added real fixture tests in `internal/ingest/espn/boxscore_test.go` (`summary_401873043.json`, `summary_401873045.json`, `summary_401873050.json`, updated `summary_week9_featured.json` expectations) and `internal/ingest/espn/gamelog_test.go` (`gamelog_burrow.json`, `gamelog_chase.json`, `gamelog_hall.json`, `gamelog_kicker.json`, plus defensive interception isolation).

## Deviations

None.

## Open issues

None.

## Next-phase notes

`espn.PlayerBoxStats` now populates all 14 new stat sources (`Passing.Completions`, `Passing.PassingAttempts`, `Passing.Interceptions`, `Rushing.LongRushing`, `Receiving.Targets`, `Receiving.LongReception`, `Defense.Sacks`, `Defense.SoloTackles`, `Defense.TotalTackles`), and `espn.GameLog.Markets` emits all matching offensive/kicking series. The next task can wire them directly into `internal/grader/grader.go` and `internal/progress/`.
