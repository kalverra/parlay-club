# Design: Real completed-week sandbox data and admin controls

## Context

`SUNDAY_SANDBOX=1` wires `cmd/server/sandbox.go` (`sandboxRuntime`) to `internal/sandbox`:

- **Transport and registry (`internal/sandbox/transport.go`, `internal/sandbox/registry.go`):** `NewTransport` is a
  fail-closed `http.RoundTripper` shared by the ordinary `espn`, `weather`, `odds`, and `nflverse` clients. `Week9`
  preloads 100 fixtures (57 captured, 43 derived) from `internal/ingest/*/testdata/` plus 4 labeled empty fallbacks
  (`props-empty`, `summary-empty`, `roster-empty`, `gamelog-empty`) that return `X-Sandbox-Replay: empty`.
- **Stage and clock (`internal/sandbox/scenario.go`, `internal/sandbox/plan.go`, `internal/sandbox/state.go`):**
  `Scenario` supplies one injected `Now()` clock shared by `refresh`, `slips`, and `web`. Four stages (`morning`,
  `early-loss`, `all-clear`, `sunday-complete`) rebuild the morning baseline, advance the clock and replay stage,
  finalize the shared slip, run `refresher.RunOnce`, and apply scripted manual grades via `slips.Service.SetLegResult`.
- **Reset and seed (`internal/sandbox/reset.go`, `internal/sandbox/seed.go`):** `Clear` wipes all disposable tables
  (including `api_responses` and `api_bodies`) in one transaction while preserving `sandbox_state`. `SeedScenario`
  creates three shared personas (`ada`, `ben`, `cleo`) in `Sunday Sandbox`, one outsider (`dex`), and one `OPEN` slip
  with 6 pending legs.
- **Record Book replay (`internal/replay/replay.go`, `internal/replay/record.go`):** `replay.LoadDataset` computes
  pre-kickoff `Parlay grade` and leg `Price tag` values exclusively from `api_responses` / `api_bodies` rows with
  `fetched_at < game.Kickoff` (`odds:lines`, `odds:props:{gameID}`, `espn:roster:{teamID}`), never falling back to live
  tables. Because the sandbox bypasses `archive.Transport` and clears `api_responses`, any settled slip in the sandbox
  currently has no archived pre-kickoff odds and renders without `Parlay grade` or `Process vs. Outcome` stamps.
- **Web shell (`internal/web/page.go`, `internal/web/routes.go`, `web/templates/layout.html`):** Every authenticated
  screen constructs `web.Page` through `slipHandlers.page` (`internal/web/slips.go`) or `researchHandlers.page`
  (`internal/web/research.go`) and renders through `layout.html`. The standalone sandbox page lives at
  `GET /dev/sandbox` with HTMX actions at `POST /dev/sandbox/{reset,stage,persona,reminders}` returning
  `Hx-Refresh: true`.

```mermaid
flowchart TD
  MAIN["cmd/server/main.go"] -->|"SUNDAY_SANDBOX=1"| RT["cmd/server/sandbox.go (sandboxRuntime)"]
  RT --> REG["internal/sandbox/registry.go (Week9: 57 captured, 43 derived)"]
  RT --> SEED["internal/sandbox/seed.go (1 open week, 0 prior weeks)"]
  RT --> ROUTES["/dev/sandbox/* (standalone page only)"]
  WEB["internal/web (slips, research, record)"] --> LAYOUT["web/templates/layout.html"]
  REC["internal/web/record.go"] --> REPLAY["internal/replay (reads api_responses < kickoff)"]
  RT -. "clears api_responses, never archives" .-> REPLAY
```

## Approach

Three cohesive additions keep the existing fail-closed replay architecture intact while fixing data realism, Record Book
history, and in-app navigation:

1. **Real completed-week captures with deterministic stage derivation (`internal/sandbox`).**
2. **Replay-ready multi-week Record Book history seeded alongside the active week (`internal/sandbox/history.go`).**
3. **A collapsible, phone-first sandbox control drawer mounted in `layout.html` only in sandbox mode (`internal/web` +
   `cmd/server/sandbox.go`).**

### 1. Real completed-week fixtures and deterministic stage scoreboards

Rather than committing three 600 KB hand-edited stage scoreboards, the registry stores one unedited real captured final
ESPN scoreboard for a recent completed NFL week and derives intermediate stage scoreboards deterministically in memory
during registry construction:

```mermaid
flowchart LR
  FINAL["Captured real final ESPN scoreboard"] -->|"unedited"| SC["sunday-complete (all games final)"]
  FINAL -->|"DeriveScoreboard(Morning)"| MORN["morning (all games STATUS_SCHEDULED, 0-0)"]
  FINAL -->|"DeriveScoreboard(EarlyLoss)"| LIVE["early-loss (early window IN_PROGRESS via real linescores, later scheduled)"]
  FINAL -->|"DeriveScoreboard(AllClear)"| CLEAR["all-clear (Thu/Sun games real final, Mon game scheduled)"]
```

- **`DeriveScoreboard(finalJSON []byte, stage Stage, clock time.Time) ([]byte, error)`** in `internal/sandbox/derive.go`
  parses the real ESPN scoreboard JSON as a generic map/slice structure (preserving all provider fields, venues, teams,
  broadcasts, and IDs) and transforms only each event's competition status, clock, scores, and linescores according to
  the stage:
  - `sunday-complete`: returns the unedited captured final bytes (`Provenance: Captured`).
  - `morning`: sets every event to `STATUS_SCHEDULED` (`pre`), zeroes scores, clears linescores and winner flags.
  - `early-loss`: marks the early-window game(s) `STATUS_IN_PROGRESS` (`in`) at Q3 using partial scores summed from the
    real captured Q1–Q2/Q3 linescores, while keeping later-window games `STATUS_SCHEDULED`.
  - `all-clear`: keeps Thursday and Sunday games at their real final state and resets Monday night game(s) to
    `STATUS_SCHEDULED`.
- **Fixture coverage and bounds:**
  - Full-slate real captures: final ESPN scoreboard, pre-kickoff game lines and events (from an archived real week or
    one-time capture), outdoor weather forecasts, and nflverse season CSVs (players, team stats, player stats, snap
    counts).
  - Multi-game props and research: real captured prop boards, team rosters, and ESPN game summaries across a
    representative multi-game subset (4–6 games spanning early, late, and primetime windows, including games referenced
    by seeded picks), plus real captured player game logs for players on those prop boards and seeded picks.
  - Labeled empty fallbacks (`props-empty`, `summary-empty`, `roster-empty`, `gamelog-empty`) remain registered so any
    uncaptured game or long-tail player renders its normal empty state without inflating repo size.
- **Stage coherence:** `SeedScenario` seeds the active week's 6 legs against real games and lines from the captured
  slate. `StagePlan` keeps `morning`, `early-loss`, `all-clear`, and `sunday-complete` as the four discrete stages.
  `refresher.RunOnce` runs at each stage's clock; for `all-clear` and `sunday-complete`, real final scores align with
  the seeded picks (and `applyPlan` still ensures deterministic outcomes for `early-loss` and any scripted leg).

**Rejected alternative:** Capturing live pre-kickoff and mid-game ESPN scoreboards after a week finishes is impossible
from public endpoints, and maintaining hand-edited JSON copies drifts whenever the fixture week changes. In-memory
derivation from the real final capture keeps one source of truth and removes ~1.8 MB of hand-edited fixtures.

### 2. Multi-week Record Book history with replayable pre-kickoff archives

`SeedHistory` (`internal/sandbox/history.go`) runs right after `SeedScenario` inside `rebuildMorning` (before
`publishSeed` and `replayCache.InvalidateAll`). It populates 3–4 prior completed weeks in the same season plus a
pre-kickoff archive snapshot for the active week:

```mermaid
sequenceDiagram
  participant RT as sandboxRuntime.rebuildMorning
  participant Seed as sandbox.SeedScenario
  participant Hist as sandbox.SeedHistory
  participant DB as db.Store (SQLite)
  participant Replay as replay.Cache

  RT->>Seed: create personas, shared group, active week slip
  RT->>Hist: seed 3-4 prior completed weeks + pre-kickoff archives
  Hist->>DB: upsert prior weeks & final games
  Hist->>DB: SaveAPIResponse(odds:lines, espn:roster) with FetchedAt < kickoff
  Hist->>DB: create GRADED slips, legs, leg_votes, wagers
  Hist->>DB: SaveAPIResponse(active week odds:lines & rosters at MorningTime)
  RT->>Replay: InvalidateAll()
```

- **Record Book coverage:** Across the 3–4 prior weeks in the `Sunday Sandbox` group:
  - Each shared persona (`Ada`, `Ben`, `Cleo`) gets at least 6–8 decided legs so every member clears `MinDecidedLegs`
    (6) for Hit% and `ImpliedLift`, and earns deterministic tags (including praise tags like `Ball Knower` / `Sniper` /
    `Film Room God` and insult tags like `Parlay Terrorist` / `Fraud` / `Certified Donkey`).
  - Settled slips cover all four `Process vs. Outcome` quadrants (`Clean Hit`, `Tough Beat`, `Total Bailout`,
    `Book Donation`), a sole-loser `Parlay Terrorist` loss, and multi-week win/loss streaks.
  - Seeded `leg_votes` (net upvotes and downvotes) exercise `Told You So` and `Fraud`.
  - Seeded personal `wagers` (with stakes, odds, optional boost, and protection fee) exercise Dollar P/L on `/record`
    and `/record/members/{id}`.
- **Leak-free replay wiring:** For each prior week (and the active week at `MorningTime`), `SeedHistory` writes
  real-shaped pre-kickoff `odds:lines` and team `espn:roster:{id}` payloads via `store.SaveAPIResponse` with `FetchedAt`
  strictly before the earliest kickoff of that week. `replay.LoadDataset` reads them through the exact production path
  and produces real `Parlay grade` (`A`–`F`) and `Price tag` (`Good Price`, `Fair Price`, `Rip Off`) values—with zero
  changes to `internal/replay` or `internal/record`.

**Rejected alternative:** Writing fake grades into a bypass table or mocking `replay.Cache` in sandbox mode would hide
regressions in `internal/replay` and `internal/record`. Seeding `api_responses` at pre-kickoff timestamps exercises the
real replay pipeline end to end.

### 3. Phone-first in-app sandbox control drawer

Instead of a persistent footer bar that competes with mobile navigation and the pick tray, sandbox mode adds a compact
collapsible trigger pill in the sticky `<header>` that opens a native `<dialog class="leg-sheet">` bottom sheet on
phones (and compact modal on desktop):

```mermaid
sequenceDiagram
  participant User as Developer (any screen)
  participant Header as layout.html header pill
  participant Dialog as #sandbox-drawer-dialog
  participant Server as sandboxRuntime (/dev/sandbox/*)

  User->>Header: tap stage/persona pill
  Header->>Dialog: open dialog + HTMX GET /dev/sandbox/drawer
  Server-->>Dialog: render sandbox-drawer partial (stages, personas, reset, reminders)
  User->>Server: POST /dev/sandbox/stage or /dev/sandbox/persona
  Server-->>User: set cookies + Hx-Refresh: true (reloads current screen in place)
```

- **Minimal `web.Page` seam (`internal/web/page.go`, `internal/web/routes.go`):**

  ```go
  // SandboxChrome holds the compact header trigger state rendered only when
  // SUNDAY_SANDBOX=1. A nil pointer omits all sandbox markup.
  type SandboxChrome struct {
      StageLabel  string
      PersonaName string
  }
  ```

  - `Page.Sandbox *SandboxChrome` is `nil` outside sandbox mode.
  - `web.Dependencies.SandboxChrome func(context.Context) *SandboxChrome` is populated in `cmd/server/main.go` only when
    `cfg.Sandbox` is true, reading `sandboxRuntime.scenario.Stage()` and `auth.UserFrom(ctx)` with zero extra DB queries
    per page load.
  - Both `slipHandlers.page` and `researchHandlers.page` (plus `sandboxRuntime.controls`) call `d.SandboxChrome(ctx)`
    when non-nil.

- **Drawer endpoint and template (`cmd/server/sandbox.go`, `web/templates/layout.html`, `web/templates/partials.html`,
  `web/static/app.js`):**
  - `layout.html` renders the compact header button (`id="sandbox-drawer-trigger"`, showing the active stage short label
    and persona initials/name on `sm:`) and `<dialog id="sandbox-drawer-dialog" class="leg-sheet">` only when
    `{{if .Sandbox}}`.
  - `GET /dev/sandbox/drawer` (mounted only inside `sandboxRuntime.MountRoutes`, behind the same auth, group, and CSRF
    middleware) renders the `sandbox-drawer` partial containing:
    - Stage buttons (`Before game` / `morning`, `During game` / `early-loss`, `After games` / `all-clear` &
      `sunday-complete`) posting to `POST /dev/sandbox/stage`.
    - Persona buttons (`Ada`, `Ben`, `Cleo`, `Dex`, plus the shared invite link when viewing `Dex`) posting to
      `POST /dev/sandbox/persona`.
    - Quick actions (`Reset to morning` via `POST /dev/sandbox/reset`, `Send reminders` via
      `POST /dev/sandbox/reminders`, and a link to the full `/dev/sandbox` page).
  - `app.js` wires `#sandbox-drawer-trigger` to open `#sandbox-drawer-dialog` via `showModal()` (same pattern as
    `#bug-report-trigger` and `#bet-add-dialog`), while HTMX (`hx-get="/dev/sandbox/drawer"` targeting
    `#sandbox-drawer-body`) loads fresh drawer state on open.

## Verification

- **Standard suite:** `go generate ./... && golangci-lint run ./... && go test -race ./...`.
- **Fixture and derivation tests (`internal/sandbox/sandbox_test.go`, `internal/sandbox/derive_test.go`):**
  - Real completed-week registry loads cleanly with zero missing files or duplicate keys.
  - `DeriveScoreboard` produces valid ESPN scoreboard JSON for `morning` (all scheduled, 0–0), `early-loss` (early
    window live with non-zero partial scores, later games scheduled), `all-clear` (Sunday games final, Monday game
    scheduled), and `sunday-complete` (byte-identical to the captured final scoreboard).
  - Multiple games return non-empty real props, rosters, injury summaries, and player game logs; uncaptured games and
    long-tail players return labeled `X-Sandbox-Replay: empty` fallbacks; unknown hosts/weeks/stages fail closed.
- **Record Book history and replay tests (`internal/sandbox/history_test.go`, `cmd/server/sandbox_test.go`):**
  - Fresh boot and reset seed 3–4 prior completed weeks with archived pre-kickoff odds/rosters.
  - `GET /record` and `GET /record/members/{id}` render qualified members (`Hit%` not `–`), earned tags, Dollar P/L, and
    non-empty `Parlay grade` + `Process vs. Outcome` badges (`Clean Hit`, `Tough Beat`, `Total Bailout`,
    `Book Donation`) computed by `replay.Cache`.
  - Advancing to `all-clear` or `sunday-complete` invalidates `replay.Cache` and includes the settled active-week slip
    with its own `Parlay grade` and `Process vs. Outcome` stamp.
- **In-app drawer and production-guard tests (`internal/web/layout_test.go`, `cmd/server/sandbox_test.go`):**
  - In sandbox mode, authenticated pages (`/`, `/groups/{id}/week`, `/record`, `/research`) render the
    `#sandbox-drawer-trigger` button and `#sandbox-drawer-dialog`; `GET /dev/sandbox/drawer` returns stage, persona,
    reset, and reminder forms; posting stage/persona switches from the drawer returns `Hx-Refresh: true` with updated
    cookies and state.
  - Outside sandbox mode (`SUNDAY_SANDBOX` unset), `Page.Sandbox` is `nil`, no sandbox markup appears in rendered HTML,
    and `GET /dev/sandbox/drawer` returns `404`.
- **Manual phone-width check:** Start `mise run sandbox`, open at 375px width, verify the header trigger does not wrap
  or crowd the top bar, open the bottom-sheet drawer on `/record`, `/research`, and `/slips/{id}`, switch stages and
  personas in place, and verify Record Book tags and Process vs. Outcome badges render cleanly.

## Risks

- **Provider schema drift in captured fixtures:** If ESPN or Parlay API response shapes differ slightly from the old
  Week 9 files (missing fields, null nested objects, or different team IDs), `refresh.RunOnce` or `DeriveScoreboard`
  could fail at sandbox boot. Mitigation: `internal/sandbox/sandbox_test.go` and `cmd/server/sandbox_test.go` exercise
  every ingest client and all four stages offline, failing loudly in CI.
- **Archive replay mismatch for seeded history:** `replay.LoadDataset` silently skips pre-kickoff odds if `FetchedAt` is
  not strictly before `game.Kickoff` or if event team names/kickoffs do not match `games` rows. Mitigation: server tests
  assert non-empty `Parlay grade` and `Process vs. Outcome` badges on `/record` rather than just HTTP 200.
- **Repository bloat from fixtures:** Committing too many full ESPN rosters or player game logs slows git and sandbox
  startup. Mitigation: cap captured prop boards and game logs to the representative multi-game subset and keep labeled
  empty fallbacks for the rest.
- **Mobile header crowding at 375px:** Adding another button to the sticky top bar alongside home, group switcher, week
  label, theme cycle, bug report, and avatar could overflow narrow phone screens. Mitigation: keep the sandbox trigger
  icon-compact on narrow screens (stage label shown at `sm:`+) and verify manually at 375px.

## TODO

### Phase 1: Real completed-week fixtures and deterministic stage derivation

Complexity: medium (spans ESPN/odds/weather/nflverse fixtures, pure scoreboard derivation, and active-week seed/stage
invariants across internal/sandbox and cmd/server)

Risk: medium (fixture shape or kickoff/team matching drift can break sandbox boot or stage transitions, though offline
sandbox and server tests verify every client and stage)

- [x] Add `internal/sandbox/derive.go` with `DeriveScoreboard` to build `morning`, `early-loss`, and `all-clear`
  scoreboards deterministically from a real captured final ESPN scoreboard, with unit tests covering status
  transitions, linescore-derived live scores, and byte-identical `sunday-complete` output.
- [x] Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures (final ESPN scoreboard,
  pre-kickoff game lines, outdoor weather, nflverse CSVs, and multi-game prop boards, rosters, injury summaries, and
  player game logs while retaining labeled empty fallbacks), update `internal/sandbox` registry, clock, seed legs,
  and stage plans to match, and verify all four stages end to end in `internal/sandbox` and `cmd/server` tests.
- [x] Docs: update `docs/reference/sandbox-replay.md` and `internal/ingest/*/testdata/README.md` with the new
  completed-week fixture provenance and deterministic stage derivation.

### Phase 2: Replay-ready multi-week Record Book history

Complexity: medium (coordinates prior-week games, settled slips, votes, wagers, and pre-kickoff `api_responses` archive
matching against `internal/replay` and `internal/record` rules)

Risk: medium (timestamp or event-matching mismatches silently omit `Parlay grade` and `Process vs. Outcome` badges;
mitigated by asserting rendered grades, tags, and Dollar P/L in `cmd/server/sandbox_test.go`)

- [x] Add `internal/sandbox/history.go` (`SeedHistory`) to seed 3–4 prior completed weeks with final games, pre-kickoff
  archived odds/roster snapshots (plus the active week's pre-kickoff snapshot), settled slips across all four
  `Process vs. Outcome` quadrants and a sole-loser `Parlay Terrorist` loss, 6+ decided legs per shared persona,
  `leg_votes`, and personal `wagers`, wired into `sandboxRuntime.rebuildMorning`.
- [x] Verify in `internal/sandbox` and `cmd/server/sandbox_test.go` that `/record` and `/record/members/{id}` render
  qualified members, earned tags, Dollar P/L, and replayed `Parlay grade` + `Process vs. Outcome` stamps after boot,
  reset, and stage transitions.
- [x] Docs: update `docs/reference/sandbox-replay.md` to document seeded prior-week Record Book history and pre-kickoff
  archive seeding.

### Phase 3: Phone-first in-app sandbox control drawer

Complexity: low (follows the existing `<dialog class="leg-sheet">` and HTMX partial pattern across `internal/web`,
`web/templates`, and `cmd/server/sandbox.go`)

Risk: medium (touches shared `layout.html` chrome where phone-width layout regressions are only partially checked by Go
HTML tests, though production absence and route 404s are verified automatically)

- [x] Add `SandboxChrome` to `web.Page` and `web.Dependencies`, wire it in `cmd/server/main.go` only when `cfg.Sandbox`
  is true, and mount `GET /dev/sandbox/drawer` in `cmd/server/sandbox.go` returning the `sandbox-drawer` partial
  with before/during/after stage controls, persona switcher, outsider invite link, reset, and reminders.
- [x] Render the compact header trigger button and `#sandbox-drawer-dialog` in `web/templates/layout.html` (only when
  `.Sandbox` is non-nil) with minimal open/close wiring in `web/static/app.js`, and add layout and server tests
  proving in-place stage/persona switching in sandbox mode and zero sandbox markup or routes outside sandbox mode.
- [x] Docs: update `docs/reference/sandbox-replay.md`, `docs/reference/routes.md`, and `docs/guides/local-dev.md` to
  document the in-app sandbox drawer and `GET /dev/sandbox/drawer`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
