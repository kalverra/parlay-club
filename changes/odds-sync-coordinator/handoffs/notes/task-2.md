# Task 2 Notes

## Done

- Added [map.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map.go) with `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, and `MapProps`.
- Added [merge.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/merge.go) with `MergeOdds`, `MergeEnrichedOdds`, and `dropAltRowsMatchingPrimary`.
- Added [map_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map_test.go) covering ML/spread/total mapping, started-game filtering, DraftKings team-total subjects, player-candidate deduplication, FanDuel `42.*` link priority, `EventSid` backfill, and `IsAlt` collision dropping.
- Verified with `go test -race ./internal/oddsync/... && golangci-lint run ./internal/oddsync/...` (passing, 0 issues).

## Deviations

- `MapLine` guards `line.Team != ""` before matching `game.HomeTeam`/`game.AwayTeam` so an empty team string cannot match an unpopulated team field.
- `MapProps` handles a nil `resolver` by keeping `prop.PlayerName` unlinked rather than panicking.

## Open issues

None.

## Next-phase notes

Implement `oddsync.Coordinator` (`SyncWeekLines`, `SyncGameProps`, `PrefillGameProps`, `FetchEnrichMatches`, `EnrichWeekLines`, `EnrichGameProps`) using the pure mapping and merge helpers from `internal/oddsync/map.go` and `internal/oddsync/merge.go`.

## Commit

feat(oddsync): add pure line/prop mapping and merging

Extracts game-line and prop row mapping plus merge logic into `internal/oddsync` so `internal/refresh` and `internal/replay` can share one implementation without duplicating DraftKings team-total matching or FanDuel link-priority rules.
