# Phase 1: Phase 1: Extract plays from ESPN summary

## Done

### Task 1: Decode `drives.previous` and `drives.current` from ESPN `/summary` into `BoxScore.Plays` in `internal/ingest/espn/boxscore.go` and `internal/ingest/espn/summary.go`, filtering administrative plays and verifying against existing `summary_week9_featured.json` and `summary_401873043.json` fixtures.

- Added `Play` struct and `BoxScore.Plays` slice in `internal/ingest/espn/boxscore.go` (`ID`, `Period`, `Clock`, `Text`, `Type`, `TeamAbbrev`, `Yards`, `ScoringPlay`, `Turnover`).
- Decoded `drives.previous` and `drives.current` inside `rawSummaryBoxScore` (`parsePlays`), filtering empty/administrative plays (`End Period`, `End of Half`, `End of Game`, `End of Overtime`, `Timeout`, `Official Timeout`, `Two-minute warning`, `Coin Toss`, `Injury Timeout`) and deduplicating by play ID.
- Updated `internal/ingest/espn/summary.go` doc comments for `GameSummary` and `Summary`, which share `rawSummaryBoxScore` and `parseBoxScore`.
- Added fixture and unit tests in `internal/ingest/espn/boxscore_test.go` and `internal/ingest/espn/summary_test.go` verifying `summary_week9_featured.json` (144 plays, 9 scoring, 1 turnover), `summary_401873043.json` (166 plays, 7 scoring, 4 turnovers), and `drives.current` merging/filtering.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`BoxScore.Plays` preserves drive/play order from `drives.previous` followed by `drives.current`, with `TeamAbbrev` populated from `drive.team.abbreviation` (e.g. `LAR`, `WSH`, `ATL`, `CIN`).

## Files touched

- `internal/ingest/espn/boxscore.go`
- `internal/ingest/espn/boxscore_test.go`
- `internal/ingest/espn/summary.go`
- `internal/ingest/espn/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: generate 700ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
