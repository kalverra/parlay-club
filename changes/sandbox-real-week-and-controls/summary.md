---
slug: sandbox-real-week-and-controls
run: 20261202-220323-sandbox-real-week-and-controls
outcome: done
generated: 2026-12-03T01:30:26Z
---

# Run summary: sandbox-real-week-and-controls

## Outcome

- Status: done
- Branch: sandbox-real-week-and-controls
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 9 of 9
- Phases: 3
- Checkpoints: 10
- Duration: 34m40s
- Cost: $—
- Fresh input tokens: 2046725
- Cache read tokens: 30702859
- Cache write tokens: 0
- Output tokens: 276938

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 28799047 | $— |
| gemini-4-neon-medium | 4227475 | $— |

## Phases

### Phase 1: Real completed-week fixtures and deterministic stage derivation

Tasks:

- [x] Add `internal/sandbox/derive.go` with `DeriveScoreboard` to build `morning`, `early-loss`, and `all-clear` scoreboards deterministically from a real captured final ESPN scoreboard, with unit tests covering status transitions, linescore-derived live scores, and byte-identical `sunday-complete` output.
- [x] Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures (final ESPN scoreboard, pre-kickoff game lines, outdoor weather, nflverse CSVs, and multi-game prop boards, rosters, injury summaries, and player game logs while retaining labeled empty fallbacks), update `internal/sandbox` registry, clock, seed legs, and stage plans to match, and verify all four stages end to end in `internal/sandbox` and `cmd/server` tests.
- [x] Docs: update `docs/reference/sandbox-replay.md` and `internal/ingest/*/testdata/README.md` with the new completed-week fixture provenance and deterministic stage derivation.

Phase totals: 3 checkpoints, 10m48s, $—, 3079824 input / 62379 output / 2795250 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/sandbox/derive.go` with `DeriveScoreboard` to build `morning`, `early-loss`, and `all-clear` scoreboards deterministically from a real captured final ESPN scoreboard, with unit tests covering status transitions, linescore-derived live scores, and byte-identical `sunday-complete` output.

- Added `DeriveScoreboard` in `internal/sandbox/derive.go` to derive `morning`, `early-loss`, and `all-clear` ESPN scoreboards deterministically from a captured final scoreboard JSON while returning a byte-identical clone for `sunday-complete`.
- Preserved top-level provider metadata, teams, venues, broadcasts, and JSON number formatting via `json.Decoder.UseNumber()`.
- Derived `early-loss` Q3 live scores and truncated `linescores` from periods 1–3, and cleared `winner` flags and `linescores` on scheduled or in-progress games.
- Added unit tests in `internal/sandbox/derive_test.go` covering `sunday-complete` byte identity, `morning` / `early-loss` / `all-clear` status transitions through `espn.Client.Scoreboard`, linescore-derived live scores, determinism, and invalid input handling.

### Task 2: Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures (final ESPN scoreboard, pre-kickoff game lines, outdoor weather, nflverse CSVs, and multi-game prop boards, rosters, injury summaries, and player game logs while retaining labeled empty fallbacks), update `internal/sandbox` registry, clock, seed legs, and stage plans to match, and verify all four stages end to end in `internal/sandbox` and `cmd/server` tests.

- Captured the real completed 2026 Week 9 ESPN final scoreboard (`scoreboard_week9_final.json`), removed the three hand-edited stage scoreboards (`scoreboard_week9_live.json`, `scoreboard_week9_final_sunday.json`, `scoreboard_week9_complete.json`), and wired `internal/sandbox/registry.go` to derive `morning`, `early-loss`, and `all-clear` scoreboards in memory via `DeriveScoreboard`.
- Replaced the 9 synthesized outdoor weather fixtures with real unedited Open-Meteo archive captures for Week 9 kickoff windows, retaining `forecast_lumen.json` as captured.
- Added multi-game ESPN rosters, injury summaries, 12 player game logs, and roster-grounded prop boards across 4 additional Week 9 games (`401873045`, `401873043`, `401873049`, `401873050`) alongside the featured game (`401873038`) while keeping all labeled empty fallbacks.
- Updated `AllClearTime()` to `2026-11-09T05:00:00Z` (after Sunday Night Football and before Monday Night Football), updated `LegDefinitions()` (`LegBenPackersML`, `LegCleoFeaturedUnder`, `LegCleoPackersOver`) to match real Week 9 winning outcomes, and updated `internal/sandbox`, `cmd/server` tests, and `docs/reference/sandbox-replay.md`.

### Task 3: Docs: update `docs/reference/sandbox-replay.md` and `internal/ingest/*/testdata/README.md` with the new completed-week fixture provenance and deterministic stage derivation.

- Updated [docs/reference/sandbox-replay.md](docs/reference/sandbox-replay.md) to document `DeriveScoreboard` in `internal/sandbox/derive.go`, the 15-game completed Week 9 slate, the five covered Week 9 games (prop boards, 10 team rosters, 5 summaries, and 16 player game logs), the 10 real Open-Meteo captures, and the updated empty fallback and test descriptions.
- Updated [internal/ingest/espn/testdata/README.md](internal/ingest/espn/testdata/README.md) so empty fallback descriptions (`roster_empty.json`, `summary_empty.json`, `gamelog_empty.json`) reflect the five covered Week 9 games and 16 captured prop-board athletes.
- Verified `internal/ingest/{odds,weather,nflverse}/testdata/README.md` already document all current fixtures and their provenance, and ran `good-vibes docs lint` with zero errors or warnings on `docs/reference/sandbox-replay.md`.

### Phase 2: Replay-ready multi-week Record Book history

Tasks:

- [x] Add `internal/sandbox/history.go` (`SeedHistory`) to seed 3–4 prior completed weeks with final games, pre-kickoff archived odds/roster snapshots (plus the active week's pre-kickoff snapshot), settled slips across all four `Process vs. Outcome` quadrants and a sole-loser `Parlay Terrorist` loss, 6+ decided legs per shared persona, `leg_votes`, and personal `wagers`, wired into `sandboxRuntime.rebuildMorning`.
- [x] Verify in `internal/sandbox` and `cmd/server/sandbox_test.go` that `/record` and `/record/members/{id}` render qualified members, earned tags, Dollar P/L, and replayed `Parlay grade` + `Process vs. Outcome` stamps after boot, reset, and stage transitions.
- [x] Docs: update `docs/reference/sandbox-replay.md` to document seeded prior-week Record Book history and pre-kickoff archive seeding.

Phase totals: 3 checkpoints, 10m32s, $—, 16384186 input / 126993 output / 15618634 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Phone-first in-app sandbox control drawer

Tasks:

- [x] Add `SandboxChrome` to `web.Page` and `web.Dependencies`, wire it in `cmd/server/main.go` only when `cfg.Sandbox` is true, and mount `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go` returning the `sandbox-drawer` partial with before/during/after stage controls, persona switcher, outsider invite link, reset, and reminders.
- [x] Render the compact header trigger button and `#sandbox-drawer-dialog` in `web/templates/layout.html` (only when `.Sandbox` is non-nil) with minimal open/close wiring in `web/static/app.js`, and add layout and server tests proving in-place stage/persona switching in sandbox mode and zero sandbox markup or routes outside sandbox mode.
- [x] Docs: update `docs/reference/sandbox-replay.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` to document the in-app sandbox drawer and `GET /dev/sandbox/drawer`.

Phase totals: 4 checkpoints, 12m38s, $—, 9815269 input / 75916 output / 9043287 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `SandboxChrome` to `web.Page` and `web.Dependencies`, wire it in `cmd/server/main.go` only when `cfg.Sandbox` is true, and mount `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go` returning the `sandbox-drawer` partial with before/during/after stage controls, persona switcher, outsider invite link, reset, and reminders.

- Added `SandboxChrome` (`StageLabel`, `PersonaName`) to `web.Page` and `SandboxChrome func(context.Context) *SandboxChrome` to `web.Dependencies`, populated in `slipHandlers.pageWithTab` and `researchHandlers.page`.
- Wired `SandboxChrome` in `cmd/server/main.go` (and `openSandboxApp` in `cmd/server/sandbox_test.go`) only when `cfg.Sandbox` is true, leaving `Page.Sandbox` nil in non-sandbox builds.
- Added `sandboxRuntime.Chrome`, `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go`, and the `sandbox-drawer` partial in `web/templates/partials.html` (registered in `internal/web/render.go`) with before/during/after stage controls, persona switcher, outsider invite link, reminders, and reset.
- Added `TestSandboxDrawerEndpointAndChrome` in `cmd/server/sandbox_test.go` covering unauthenticated redirects, rendered drawer controls, and `SandboxChrome` labels.

### Task 8: Render the compact header trigger button and `#sandbox-drawer-dialog` in `web/templates/layout.html` (only when `.Sandbox` is non-nil) with minimal open/close wiring in `web/static/app.js`, and add layout and server tests proving in-place stage/persona switching in sandbox mode and zero sandbox markup or routes outside sandbox mode.

- Rendered `#sandbox-drawer-trigger` in the sticky `<header>` (icon-compact on narrow phones, `Stage · Persona` label at `sm:`) and `#sandbox-drawer-dialog` in `web/templates/layout.html` only when `.Sandbox` is non-nil, loading `/dev/sandbox/drawer` via HTMX into `#sandbox-drawer-body`.
- Wired open, close button (`data-close-sandbox-drawer`), backdrop click, and body cleanup on close for `#sandbox-drawer-dialog` in `web/static/app.js`.
- Added `TestLayoutSandboxDrawerTriggerAndDialog` and `TestLayoutMatchesAppJSSandboxDrawerIDs` in `internal/web/layout_test.go`.
- Added `TestSandboxInPlaceStageAndPersonaSwitching` and `TestNonSandboxModeOmitsSandboxMarkupAndRoutes` in `cmd/server/sandbox_test.go`.

### Task 9: Docs: update `docs/reference/sandbox-replay.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` to document the in-app sandbox drawer and `GET /dev/sandbox/drawer`.

- Updated `docs/reference/routes.md` to document `GET /dev/sandbox/drawer`, `POST /dev/sandbox/reminders`, `web.SandboxChrome`, and the `#sandbox-drawer-trigger` / `#sandbox-drawer-dialog` layout behavior.
- Updated `docs/reference/sandbox-replay.md` with an `In-app sandbox drawer` section covering `web.Page.Sandbox`, the header trigger and bottom-sheet dialog, `GET /dev/sandbox/drawer` controls, and the new layout and server tests.
- Updated `docs/guides/local-dev.md` under `Sandbox controls` to explain opening the in-app drawer from the header pill on any screen alongside `/dev/sandbox`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
