# Phase 2: Phase 2: ESPN box-score and game-log parsing, grading, and live progress

## Done

### Task 3: Expand `internal/ingest/espn/boxscore.go` (completions/attempts, passing-scoped…

- Extended `espn.PassingStats`, `espn.RushingStats`, and `espn.ReceivingStats`, and added `espn.DefensiveStats` on `espn.PlayerBoxStats` in `internal/ingest/espn/boxscore.go`.
- Updated `applyStatGroup` / `applyBoxKey` to pass the lowercased group name, parse `completions/passingAttempts` via `parseSlashPair`, scope `interceptions` to `passing` only, parse `longRushing`, `receivingTargets`, and `longReception`, and scope `sacks` (`float64`), `soloTackles`, and `totalTackles` to `defensive`.
- Extended `internal/ingest/espn/gamelog.go` to emit `PASS_COMP`, `PASS_ATT`, `PASS_INT` (passing-scoped), `PASS_RUSH_YDS` (when passing yards exist), `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, and `XP_MADE`.
- Updated `docs/reference/data-sources.md` with the expanded box-score fields and game-log market series.
- Added real fixture tests in `internal/ingest/espn/boxscore_test.go` (`summary_401873043.json`, `summary_401873045.json`, `summary_401873050.json`, updated `summary_week9_featured.json` expectations) and `internal/ingest/espn/gamelog_test.go` (`gamelog_burrow.json`, `gamelog_chase.json`, `gamelog_hall.json`, `gamelog_kicker.json`, plus defensive interception isolation).

### Task 4: Add all 14 markets to `internal/grader/grader.go` (`PlayerMarketStat`), generalize…

- Added all 14 new canonical prop market cases (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `PlayerMarketStat` in `internal/grader/grader.go`.
- Generalized `evaluatePassTDs` to `evaluateDiscreteCountProp` in `internal/progress/props.go` (covering `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `PASS_INT`, `FG_MADE`, and `XP_MADE`), added `propSpecs` entries for the remaining 9 new markets, and extended `propSegmentUnit` for all 14.
- Extended `scriptMultiplier` and `blowoutDampener` in `internal/progress/situation.go` to classify passing volume/receiving, rushing/longest rush, combined pass+rush, TD scoring, kicking, and defensive markets.
- Updated `docs/reference/odds-math.md` with the new normal-model specs, discrete count model list, and situational script/blowout rules.
- Added unit tests in `internal/grader/grader_test.go` (all 23 player markets in `TestIsPlayerMarket` plus `TestGradeLeg_ExpandedMarkets` including fractional `SACKS` lines) and `internal/progress/props_test.go` (`TestEvaluateExpandedPlayerProps`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

`espn.PlayerBoxStats` now populates all 14 new stat sources (`Passing.Completions`, `Passing.PassingAttempts`, `Passing.Interceptions`, `Rushing.LongRushing`, `Receiving.Targets`, `Receiving.LongReception`, `Defense.Sacks`, `Defense.SoloTackles`, `Defense.TotalTackles`), and `espn.GameLog.Markets` emits all matching offensive/kicking series. The next task can wire them directly into `internal/grader/grader.go` and `internal/progress/`.

### Task 4

All 23 canonical player prop markets now grade against `espn.BoxScore` and evaluate live in `internal/progress` without returning `UNAVAILABLE`. Phase 3 can wire `CategoryDefense`, board/analyzer baselines, and web surfaces.

## Files touched

- `docs/reference/data-sources.md`
- `docs/reference/odds-math.md`
- `internal/grader/grader.go`
- `internal/grader/grader_test.go`
- `internal/ingest/espn/boxscore.go`
- `internal/ingest/espn/boxscore_test.go`
- `internal/ingest/espn/gamelog.go`
- `internal/ingest/espn/gamelog_test.go`
- `internal/progress/props.go`
- `internal/progress/props_test.go`
- `internal/progress/situation.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 700ms, mod 0s, lint changed: internal/grader/grader_test.go, internal/progress/props.go, test 3.8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
