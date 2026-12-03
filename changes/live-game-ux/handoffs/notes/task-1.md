## Done

- Added `Play` struct and `BoxScore.Plays` slice in `internal/ingest/espn/boxscore.go` (`ID`, `Period`, `Clock`, `Text`, `Type`, `TeamAbbrev`, `Yards`, `ScoringPlay`, `Turnover`).
- Decoded `drives.previous` and `drives.current` inside `rawSummaryBoxScore` (`parsePlays`), filtering empty/administrative plays (`End Period`, `End of Half`, `End of Game`, `End of Overtime`, `Timeout`, `Official Timeout`, `Two-minute warning`, `Coin Toss`, `Injury Timeout`) and deduplicating by play ID.
- Updated `internal/ingest/espn/summary.go` doc comments for `GameSummary` and `Summary`, which share `rawSummaryBoxScore` and `parseBoxScore`.
- Added fixture and unit tests in `internal/ingest/espn/boxscore_test.go` and `internal/ingest/espn/summary_test.go` verifying `summary_week9_featured.json` (144 plays, 9 scoring, 1 turnover), `summary_401873043.json` (166 plays, 7 scoring, 4 turnovers), and `drives.current` merging/filtering.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`BoxScore.Plays` preserves drive/play order from `drives.previous` followed by `drives.current`, with `TeamAbbrev` populated from `drive.team.abbreviation` (e.g. `LAR`, `WSH`, `ATL`, `CIN`).
