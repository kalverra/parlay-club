## Done

- Replaced `mapLineToDBOdds` in `internal/replay/replay.go` with `oddsync.MapLine`.
- Replaced `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapProps` and deleted both duplicate local helpers.
- Added `TestLoadPreKickoffGameOddsMapsDraftKingsTeamTotalsLikeLiveSync` in `internal/replay/replay_test.go` verifying DraftKings `<ABBR> <Mascot>` team-total labels (`"PHI Eagles"`, `"DAL Cowboys"`) map identically to `oddsync.MapProps` while dropping unmatched subjects (`"NYG Giants"`).
- Verified `go test -short ./internal/replay/... ./internal/oddsync/...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
