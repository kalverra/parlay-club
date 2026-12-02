# Phase 2: Phase 2: Replay-ready multi-week Record Book history

## Done

### Task 4: Add `internal/sandbox/history.go` (`SeedHistory`) to seed 3–4 prior completed weeks with final games, pre-kickoff archived odds/roster snapshots (plus the active week's pre-kickoff snapshot), settled slips across all four `Process vs. Outcome` quadrants and a sole-loser `Parlay Terrorist` loss, 6+ decided legs per shared persona, `leg_votes`, and personal `wagers`, wired into `sandboxRuntime.rebuildMorning`.

- Added `Registry.Body` in `internal/sandbox/registry.go` and `Transport.Registry` in `internal/sandbox/transport.go` so the sandbox can read loaded fixture bytes when seeding pre-kickoff archives.
- Added `internal/sandbox/history.go` (`SeedHistory`) to seed 4 prior completed weeks (Weeks 5–8) with final games, pre-kickoff `odds:lines` and `espn:roster:{id}` archives, settled slips across all four `Process vs. Outcome` quadrants (`Clean Hit`, `Total Bailout`, `Tough Beat`, `Book Donation`), a sole-loser `Parlay Terrorist` loss on Cleo, 8 decided legs per shared persona (`Ada`, `Ben`, `Cleo`), `leg_votes`, personal `wagers`, and Week 9's pre-kickoff archive at `MorningTime()`.
- Wired `sandbox.SeedHistory` into `sandboxRuntime.rebuildMorning` in `cmd/server/sandbox.go` and updated `cmd/server/sandbox_test.go` expectations for the seeded history.
- Added `internal/sandbox/history_test.go` verifying replayable `Parlay grade` values, all four `Process vs. Outcome` quadrants, Record Book qualification, streaks, tags (`Told You So`, `Ball Knower`, `Sniper`, `Natural`, `Parlay Terrorist`, `Fraud`), and wagers.

### Task 5: Verify in `internal/sandbox` and `cmd/server/sandbox_test.go` that `/record` and `/record/members/{id}` render qualified members, earned tags, Dollar P/L, and replayed `Parlay grade` + `Process vs. Outcome` stamps after boot, reset, and stage transitions.

- Wired `replay.NewCache()` into `openSandboxApp` in `cmd/server/sandbox_test.go` (`runtime.replayCache`, `runtime.slips.SetOnGradeChange`, and `webui.Dependencies.ReplayCache`) so sandbox HTTP tests exercise the real Record Book replay pipeline.
- Expanded `TestSandboxRecordBookReflectsGradedStages` in `cmd/server/sandbox_test.go` with `assertSandboxRecordBookState` to verify `/record` and `/record/members/{id}` for Ada, Ben, and Cleo after boot (`morning`), stage transitions (`early-loss`, `all-clear`, `sunday-complete` via `POST /dev/sandbox/stage`), and reset (`POST /dev/sandbox/reset`), asserting qualified members, earned tags, Dollar P/L, `Sole killer`, and replayed `Parlay grade` + `Process vs. Outcome` stamps across all four quadrants.
- Extended `TestSeedHistoryBuildsReplayableRecordBook` in `internal/sandbox/history_test.go` to verify active-week pre-kickoff roster archives at `MorningTime()` and replayable `Parlay grade` + `Process vs. Outcome` calculation when the active Week 9 slip is graded.

### Task 6: Docs: update `docs/reference/sandbox-replay.md` to document seeded prior-week Record Book history and pre-kickoff archive seeding.

- Updated `docs/reference/sandbox-replay.md` to document `SeedHistory` (`internal/sandbox/history.go`), including the 4 prior completed weeks (Weeks 5–8), settled slips across all four `Process vs. Outcome` quadrants, sole-loser `Parlay Terrorist` loss, `leg_votes`, personal `wagers`, and 8 decided legs per shared persona.
- Documented pre-kickoff `api_responses` archive seeding (`odds:lines` and 10 `espn:roster:{id}` rows per week across Weeks 5–9, totaling 55 rows) at `kickoff - 2h` for Weeks 5–8 and `MorningTime()` for Week 9.
- Updated the reset/rebuild steps, transport note, and test descriptions in `docs/reference/sandbox-replay.md` to reflect `SeedHistory`, `replay.Cache.InvalidateAll()`, `internal/sandbox/history_test.go`, and `TestSandboxRecordBookReflectsGradedStages` in `cmd/server/sandbox_test.go`.
- Verified `docs/reference/sandbox-replay.md` produces zero findings under `good-vibes docs lint`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

`SeedHistory` seeds 4 prior weeks (Weeks 5–8) with 24 historical legs, 55 `api_responses` rows, and 15 `api_bodies` rows on top of Week 9's baseline, giving `Sunday Sandbox` a `2-2-0` Record Book at `morning` and `3-2-0` at `all-clear` / `sunday-complete`.

### Task 5

`openSandboxApp` now mirrors `cmd/server/main.go` with `ReplayCache` wired, so Phase 3 drawer tests can navigate to and from `/record` and `/record/members/{id}` in the same test harness.

### Task 6

Phase 3 can now proceed to adding the collapsible, phone-first sandbox control drawer (`GET /dev/sandbox/drawer` and `Page.Sandbox` in `layout.html`), which will also need a doc update in `docs/reference/sandbox-replay.md` when that task runs.

## Files touched

- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/reference/sandbox-replay.md`
- `internal/sandbox/history.go`
- `internal/sandbox/history_test.go`
- `internal/sandbox/registry.go`
- `internal/sandbox/transport.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: no checks configured
- Rounds used: 1 of 2; verify failures: 0
