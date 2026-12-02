## Done

- Wired `replay.NewCache()` into `openSandboxApp` in `cmd/server/sandbox_test.go` (`runtime.replayCache`, `runtime.slips.SetOnGradeChange`, and `webui.Dependencies.ReplayCache`) so sandbox HTTP tests exercise the real Record Book replay pipeline.
- Expanded `TestSandboxRecordBookReflectsGradedStages` in `cmd/server/sandbox_test.go` with `assertSandboxRecordBookState` to verify `/record` and `/record/members/{id}` for Ada, Ben, and Cleo after boot (`morning`), stage transitions (`early-loss`, `all-clear`, `sunday-complete` via `POST /dev/sandbox/stage`), and reset (`POST /dev/sandbox/reset`), asserting qualified members, earned tags, Dollar P/L, `Sole killer`, and replayed `Parlay grade` + `Process vs. Outcome` stamps across all four quadrants.
- Extended `TestSeedHistoryBuildsReplayableRecordBook` in `internal/sandbox/history_test.go` to verify active-week pre-kickoff roster archives at `MorningTime()` and replayable `Parlay grade` + `Process vs. Outcome` calculation when the active Week 9 slip is graded.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`openSandboxApp` now mirrors `cmd/server/main.go` with `ReplayCache` wired, so Phase 3 drawer tests can navigate to and from `/record` and `/record/members/{id}` in the same test harness.
