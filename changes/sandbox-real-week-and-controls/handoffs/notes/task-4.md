## Done

- Added `Registry.Body` in `internal/sandbox/registry.go` and `Transport.Registry` in `internal/sandbox/transport.go` so the sandbox can read loaded fixture bytes when seeding pre-kickoff archives.
- Added `internal/sandbox/history.go` (`SeedHistory`) to seed 4 prior completed weeks (Weeks 5–8) with final games, pre-kickoff `odds:lines` and `espn:roster:{id}` archives, settled slips across all four `Process vs. Outcome` quadrants (`Clean Hit`, `Total Bailout`, `Tough Beat`, `Book Donation`), a sole-loser `Parlay Terrorist` loss on Cleo, 8 decided legs per shared persona (`Ada`, `Ben`, `Cleo`), `leg_votes`, personal `wagers`, and Week 9's pre-kickoff archive at `MorningTime()`.
- Wired `sandbox.SeedHistory` into `sandboxRuntime.rebuildMorning` in `cmd/server/sandbox.go` and updated `cmd/server/sandbox_test.go` expectations for the seeded history.
- Added `internal/sandbox/history_test.go` verifying replayable `Parlay grade` values, all four `Process vs. Outcome` quadrants, Record Book qualification, streaks, tags (`Told You So`, `Ball Knower`, `Sniper`, `Natural`, `Parlay Terrorist`, `Fraud`), and wagers.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`SeedHistory` seeds 4 prior weeks (Weeks 5–8) with 24 historical legs, 55 `api_responses` rows, and 15 `api_bodies` rows on top of Week 9's baseline, giving `Sunday Sandbox` a `2-2-0` Record Book at `morning` and `3-2-0` at `all-clear` / `sunday-complete`.

## Commit

Seed multi-week Record Book history in sandbox

Populate four prior completed weeks with pre-kickoff odds and roster archives so the sandbox Record Book exercises replayable Parlay grades, Process vs. Outcome quadrants, member tags, leg votes, and personal wagers. Archiving Week 9 at MorningTime also lets graded stages compute live replay grades through the production pipeline.
