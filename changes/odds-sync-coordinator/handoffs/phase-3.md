# Phase 3: Phase 3: Share pure row mapping with `internal/replay`

## Done

### Task 6: Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go`…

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

## Files touched

- `internal/replay/replay.go`
- `internal/replay/replay_test.go`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: generate 400ms, mod 0s, lint 8.3s, test 2.8s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
