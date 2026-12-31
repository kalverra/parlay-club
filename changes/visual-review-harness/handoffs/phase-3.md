# Phase 3: Phase 3: Seed the research showcase

## Done

### Task 4: Add `internal/sandbox/showcase.go` with two named fixtures (`research-crowded`…

- Added `internal/sandbox/showcase.go` with the `research-crowded` (`4362628`, Ja'Marr Chase) and `research-wide-markets` (`4239993`, Tee Higgins) fixtures, both derived with printed provenance notes.
- Added `SeedResearchShowcase` writing four Weeks 5–8 Bengals games with mixed indoor/outdoor weather, both roster players, five-entry game logs, five week-labeled `REC_YDS` historical lines with DK/FD values, and nflverse athlete and opponent receiver weeks, all through existing store methods.
- Called `SeedResearchShowcase` as the last data step of `rebuildMorning`, updated the reset game count from 27 to 31, and updated the sandbox info test to expect the populated fixtures map.
- Documented the showcase and its provenance in `docs/reference/sandbox-replay.md` and refreshed the `phone-review` fixture examples in `docs/guides/local-dev.md`.

### Task 5: Add a boot test in `cmd/server/sandbox_test.go` that requests both fixture paths after…

- Added `TestSandboxResearchShowcaseSurvivesResetAndEveryStage` in `cmd/server/sandbox_test.go`, requesting both showcase fixture paths after boot, after an HTTP reset, and after each of the four stages.
- Asserted five bars, five own-line ticks, weather on all five bars including `Indoor`, overall and position defense badges on every bar plus both opponent-defense badges, correlated rows, five opponent-defense bars, and the market strip with an active chip.
- Asserted the wide fixture carries all 23 market chips in its `overflow-x-auto` strip, while the crowded fixture carries a populated active strip.
- Asserted row counts stay fixed (`api_responses` 55, `api_bodies` 15, `weeks` 5, `games` 31, `groups` 5, `slips` 5, `legs` 30) and `sync_state` keeps exactly its expected source keys at every step.
- Added `syncSourceKeys` helper to read the ordered `sync_state` source list for exact comparison.

### Phase review fix

- Fixed the derived game log so each showcase bar names the team that is not Cincinnati as its opponent, and added bar-title assertions covering `@ATL`, `vs CHI`, `@LV`, `vs BAL`, and `@CLE` with no `@CIN` or `vs CIN` opponent.
- Set the featured kickoff to 2026-11-08T14:30Z to match the replayed scoreboard fixture, so the week 9 line captures at 12:30Z, before `MorningTime()` at 13:00Z.
- Built the showcase game references and game log from the single `showcaseGames()` list, keyed weekly lines by week number, and named the `weekLine` fields.
- Removed the duplicate `recYds` field and scoped the opponent-defense bar count to the `data-opp-defense-chart` slice.

## Deviations

### Task 4

- Seed nflverse athlete weeks for both fixture athletes rather than only one, so both named fixtures render the full correlated-row and usage-tile set. Both fixtures also share the comparison line `74.5` and the four past games.
- Updated `docs/guides/local-dev.md` in addition to the task's named reference doc because its text said named fixtures did not exist yet.

### Task 5

- Normal auto-grading records the `grade` sync source during `all-clear` and `sunday-complete`, so those two stages expect the morning sync key list plus `grade`; any other key still fails the exact comparison.

## Open issues

### Task 4

- None.

### Task 5

- None.

### Phase review fix

- `GET /dev/sandbox/info` is still mounted only by `sandboxRuntime`, not `cloneRuntime`, so `--reuse` still rejects a prod-clone server as "not a sandbox server" even though the design named clone servers. That remains outside this phase's touches.

## Next-phase notes

### Task 4

- Both fixture paths carry `market=REC_YDS&line=74.5`; week 8 is a push (`74.5` equals both the comparison line and that week's own line), and week 7 and week 9 are indoor, so every bar has weather text with two `Indoor` values.
- `research-crowded` exposes 7 market chips; `research-wide-markets` exposes all 23 canonical player props and has a scrolling strip with an active `REC_YDS` chip.
- The opponent-defense chart has five bars for each fixture; its bars do not get `data-bar-weather` because those games are not resolved in the showcase games.
- `GET /dev/sandbox/info` now returns both fixture entries, and the existing info-route test asserts that map is non-empty.

### Task 5

- The showcase hooks asserted through server-rendered HTML are all populated on both fixtures after every reset and stage; the test runs without a `-short` skip and takes about 1.4 seconds.

### Phase review fix

- The showcase week 9 historical line now captures at 12:30 UTC, two hours before the real 14:30 UTC featured kickoff and before `MorningTime()` at 13:00 UTC.
- The existing phase-3 next-phase note still applies: `GET /dev/sandbox/info` sits behind sign-in, and fixture resolution reads `sandbox.ShowcaseFixtures()`.

## Files touched

- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/guides/local-dev.md`
- `docs/reference/sandbox-replay.md`
- `internal/sandbox/showcase.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
