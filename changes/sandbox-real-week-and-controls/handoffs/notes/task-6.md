## Done

- Updated `docs/reference/sandbox-replay.md` to document `SeedHistory` (`internal/sandbox/history.go`), including the 4 prior completed weeks (Weeks 5–8), settled slips across all four `Process vs. Outcome` quadrants, sole-loser `Parlay Terrorist` loss, `leg_votes`, personal `wagers`, and 8 decided legs per shared persona.
- Documented pre-kickoff `api_responses` archive seeding (`odds:lines` and 10 `espn:roster:{id}` rows per week across Weeks 5–9, totaling 55 rows) at `kickoff - 2h` for Weeks 5–8 and `MorningTime()` for Week 9.
- Updated the reset/rebuild steps, transport note, and test descriptions in `docs/reference/sandbox-replay.md` to reflect `SeedHistory`, `replay.Cache.InvalidateAll()`, `internal/sandbox/history_test.go`, and `TestSandboxRecordBookReflectsGradedStages` in `cmd/server/sandbox_test.go`.
- Verified `docs/reference/sandbox-replay.md` produces zero findings under `good-vibes docs lint`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can now proceed to adding the collapsible, phone-first sandbox control drawer (`GET /dev/sandbox/drawer` and `Page.Sandbox` in `layout.html`), which will also need a doc update in `docs/reference/sandbox-replay.md` when that task runs.

## Commit

Document sandbox Record Book history and archive seeding

Update the sandbox replay reference doc so developers understand how `SeedHistory` populates completed prior weeks and pre-kickoff `api_responses` snapshots for Record Book replay. Also align the reset sequence and test descriptions with the seeded archive behavior.
