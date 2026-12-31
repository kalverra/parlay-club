---
slug: visual-review-harness
run: 20261231-173013-visual-review-harness
outcome: done
generated: 2026-12-31T18:05:00Z
---

# Run summary: visual-review-harness

## Outcome

- Status: done
- Branch: visual-review-harness
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 11
- Duration: 32m44s
- Cost: $2.65
- Fresh input tokens: 4810385
- Cache read tokens: 75840552
- Cache write tokens: 0
- Output tokens: 473535

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 13733057 | $1.64 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 67391415 | $1.00 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 21m46s | 60% |
| Worker commands | 4m3s | 11% |
| Gate checks | 1m17s | 4% |
| Review | 9m14s | 25% |
| Overlap | 3m36s | 10% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test` | other | 4 | 1m6s |
| `good-vibes verify lint` | other | 3 | 53s |
| `node scripts/phone-audit.mjs` | other | 3 | 44s |
| `set -e work=$(mktemp -d tmp/reuse-test-XXXXXX) mkdir -p "$work/data" ln -s "$PWD/web" "$work/web" go build -o "$work/server" ./cmd/server port=$(python3 -c 'import socket` | other | 1 | 26s |
| `go test ./internal/web -count=1` | test | 4 | 24s |

Duplicate work:

- `go test -short ./...`: 1 run, 10s; the gate ran `test` 4 times, 41s.
## Phases

### Phase 1: Extract the shared harness

Tasks:

- [x] Create `scripts/phone-harness.mjs` with the exports listed in Approach, moving the sandbox lifecycle, cookie client, CDP client, Chrome launch, navigation, theme setting, page expression, and validation out of `scripts/phone-audit.mjs` unchanged in behavior, plus `clipRect`, `screenshot`, `act`, and `stopAll`, declared measurement blocks, `--remote-debugging-port=0` with `DevToolsActivePort`, per-call CDP timeouts with close handling, and `SIGINT`/`SIGTERM` cleanup. Rewrite `scripts/phone-audit.mjs` to import it with the same 14 routes, thresholds, and report lines, and prove parity with the audit success line, the check count, and `--all-themes`.

Phase totals: 2 checkpoints, 5m41s, $0.19, 1433274 input / 49438 output / 1143414 cache read / 0 cache write tokens

Checkpoints: task-1, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Create `scripts/phone-harness.mjs` with the exports listed in Approach, moving the…

- Added `scripts/phone-harness.mjs` with the shared viewport/theme constants, `rowLimit`, sandbox lifecycle, cookie client, `signIn`, CDP client, Chrome launch, page opening, navigation, theme setting, page-expression measurement, validation, actions, clipping, screenshots, and idempotent `stopAll`.
- Rewrote `scripts/phone-audit.mjs` to import the harness with the same 14 routes, thresholds, checks, and report lines.
- Proved audit parity: `node scripts/phone-audit.mjs` prints `phone-audit: 84 checks passed across 14 routes, 3 viewports, and themes paper-turf, almanac`, and `--all-themes` prints 210 checks across all five themes.
- Hardened the shared plumbing: Chrome uses `--remote-debugging-port=0` with `DevToolsActivePort`, CDP calls have per-call timeouts and reject on socket close, and signal handlers clean up sandbox and Chrome resources.
- Smoke-tested `act("scroll:bottom")`, `measure`, `clipRect`, `screenshot`, and repeated `stopAll` against a live sandbox.

### Phase review fix

- `startSandbox` and `launchChrome` now register their cleanup resource as soon as the temp directory exists and before the build, health wait, or Chrome startup begins, adopting the same entry on success and stopping it on error, so `SIGINT`/`SIGTERM` can kill the child and remove both temp dirs at any point.
- Replaced `declaredBlocks` with one exported `blocksFor(route)` used by both `measure` and `validate`; the unused legacy flag fallback and the premature `research` arm are gone, and the audit calls `measure(cdp, { route })`.
- Documented the `signals`/`pickBoard` missing-block exemption in `validate` so the generic failure is not duplicated and audit output stays identical.

### Phase 2: Add the review command and the sandbox info route

Tasks:

- [x] Add sandbox-only `GET /dev/sandbox/info` in `cmd/server/sandbox.go` returning mode, stage, clock, personas, the build stamp from `runtime/debug.ReadBuildInfo`, and a `fixtures` object sourced from the showcase package (empty until Phase 3), and add the route to the outside-sandbox 404 test in `cmd/server/sandbox_test.go`.
- [x] Add `scripts/phone-review.mjs` and the `phone-review` mise task with the flags, JSON shape, fresh-build default, and reuse rules from Approach, then document the command, the Node minimum, the blocked remote images, and the reuse rules in `docs/guides/local-dev.md` and name it beside the audit in the Enforcement section of `docs/concepts/phone-ui.md`.

Phase totals: 3 checkpoints, 7m19s, $0.70, 8778653 input / 87788 output / 8147958 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 2: Add sandbox-only `GET /dev/sandbox/info` in `cmd/server/sandbox.go` returning mode…

- Added sandbox-only `GET /dev/sandbox/info` to `sandboxRuntime.MountRoutes`, returning `mode`, `stage`, RFC3339 UTC `clock`, the four personas in fixed order, the `runtime/debug.ReadBuildInfo` build stamp, and a `fixtures` object.
- Added `internal/sandbox/showcase.go` with `ShowcaseFixture` (`path`, `provenance`, `note`) and `ShowcaseFixtures()`, currently returning an empty map for Phase 3 to populate.
- Added route-level coverage for the info JSON shape, unauthenticated redirect, stage/clock updates, and `no-store`, and listed `/dev/sandbox/info` in both outside-sandbox 404 route tests and the non-page GET route tables in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`.
- `good-vibes verify lint` passes with 0 issues; focused sandbox tests pass.

### Task 3: Add `scripts/phone-review.mjs` and the `phone-review` mise task with the flags, JSON…

- Added `scripts/phone-review.mjs` with `--fixture|--route`, `--viewport`, `--theme`, repeatable `--act`, `--clip`,
  `--out`, `--reuse`, and `--allow-stale`, returning one JSON object on stdout, a human summary on stderr, and a PNG at
  `tmp/phone-review/<screen>-<viewport>-<theme>.png` by default.
- Fresh runs build a new sandbox binary and surface build failures non-zero; reuse signs in, requires
  `GET /dev/sandbox/info`, refuses non-sandbox servers with "not a sandbox server" and any stage but `morning`, and
  checks the server revision against `git rev-parse HEAD` unless `--allow-stale` is passed.
- Added the `mise run phone-review` task and documented the command, Node 22+ requirement, blocked remote images, and
  reuse rules in `docs/guides/local-dev.md`; named it beside the audit in `docs/concepts/phone-ui.md`.
- Smoke-tested fresh capture with actions and clip, reuse against a live sandbox, stale-revision refusal and
  `--allow-stale`, unknown-fixture cleanup, and `good-vibes docs lint` (0 errors).

### Phase review fix

- A fresh run no longer wraps a failing `GET /dev/sandbox/info` as "not a sandbox server"; only `--reuse` does, and a fresh run throws the plain status and body error.
- Added `GET /dev/sandbox/info` to the sandbox-only route table in `docs/reference/routes.md`.
- Made the `docs/guides/local-dev.md` examples runnable today with `--route /build` and no research-only clip, and noted that named fixtures arrive with the research showcase and `--fixture` prints `available: none (use --route)` until then.

### Phase 3: Seed the research showcase

Tasks:

- [x] Add `internal/sandbox/showcase.go` with two named fixtures (`research-crowded`, `research-wide-markets`), their athlete IDs, paths, and derived provenance notes, and `SeedResearchShowcase` writing the rows in the Approach table through existing store methods; call it as the last step of `rebuildMorning` so boot, reset, and every stage carry it; keep the registry, stages, personas, and every asserted count unchanged except `games` (27 to 31, updated in `cmd/server/sandbox_test.go`), and describe the seeded showcase and its provenance in `docs/reference/sandbox-replay.md`.
- [x] Add a boot test in `cmd/server/sandbox_test.go` that requests both fixture paths after boot, after a reset, and after each of the four stages, asserting five bars, five own-line ticks, bar weather including one indoor game, both defense badges, correlated rows, opponent-defense bars, a scrolling market strip with an active chip for the wide fixture, and the counts that must not move.

Phase totals: 4 checkpoints, 12m31s, $1.02, 59852065 input / 252152 output / 56709018 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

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

### Phase 4: Add research geometry checks to the audit

Tasks:

- [x] Add the `research` measurement block to `scripts/phone-harness.mjs` and two audit routes taken from `/dev/sandbox/info`, encode the checks listed in Approach for rules the crowded layout satisfies today, record any rule it violates as a follow-up in the handoff instead of a check, and update the Enforcement section of `docs/concepts/phone-ui.md` to name the research routes and the row budgets they hold.

Phase totals: 2 checkpoints, 6m32s, $0.61, 9604042 input / 79163 output / 8936354 cache read / 0 cache write tokens

Checkpoints: task-6, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 6: Add the `research` measurement block to `scripts/phone-harness.mjs` and two audit…

- Added the `research` measurement block to `scripts/phone-harness.mjs`, recording the research sheet, chart card top and dense/hide-results flags, chart scroll geometry, bar sizes, own-line ticks, bar weather, correlated row heights, market strip geometry and chips, beat-own-line text, opponent-defense bars, clipped identities, and the minimum visible font size.
- Added research validation for chart and market-strip scroll containment, correlated rows and market chips against `rowLimit(width)` (`64px` at 412/448, `80px` at 360), clipped identities, and the `11px` text floor; existing audit checks and messages are unchanged.
- Extended `scripts/phone-audit.mjs` to read `/dev/sandbox/info` and add one `research` route per named fixture, producing `phone-audit: 96 checks passed across 16 routes, 3 viewports, and themes paper-turf, almanac` (240 checks with `--all-themes`).
- Updated the Enforcement section of `docs/concepts/phone-ui.md` to name the two research routes and the row budgets they hold.

### Phase review fix

- `scripts/phone-audit.mjs` now throws when `/dev/sandbox/info` returns no fixtures or is missing `research-crowded` or `research-wide-markets`, so research coverage cannot silently disappear.
- `scripts/phone-harness.mjs` fails when the research market strip has no chips or the research sheet has no correlated rows, instead of iterating empty collections.
- Removed the `data-strip-scrollable` failure from research validation and kept `scrollable` as a measurement only.
- Updated the `scripts/phone-audit.mjs` header comment to name the showcase research geometry checks.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
