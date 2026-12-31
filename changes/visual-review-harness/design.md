# Design: Make phone visual review quick and repeatable

## Key decisions

**Approach.** Extract one harness module, `scripts/phone-harness.mjs`, out of `scripts/phone-audit.mjs`, keeping raw
Chrome DevTools Protocol over Node's global `WebSocket` and adding no dependency. The audit becomes a thin caller with
the same 14 routes, checks, thresholds, viewports, themes, and report lines. A new `scripts/phone-review.mjs` (mise task
`phone-review`) takes one screen, one viewport preset, one theme, optional actions, and an optional clip selector, and
returns a PNG plus JSON measurements. Fixture names resolve through one new sandbox-only route, `GET /dev/sandbox/info`,
which also reports the stage, personas, each fixture's provenance, and the server's build stamp. The showcase is derived
rows seeded by `internal/sandbox/showcase.go` at the end of every sandbox rebuild, not new replayed provider responses.
Ruled out: a route and clip flag on the audit only, a browser-automation dependency, multi-week captured fixtures, and a
fifth sandbox stage.

**Touches.** `scripts/phone-audit.mjs`, new `scripts/phone-harness.mjs` and `scripts/phone-review.mjs`, `mise.toml`,
`cmd/server/sandbox.go`, new `internal/sandbox/showcase.go`, the sandbox and server tests, `docs/concepts/phone-ui.md`,
`docs/guides/local-dev.md`, and `docs/reference/sandbox-replay.md`. Must not change: the audit's existing routes,
checks, thresholds, viewports, themes, and report format; the 212 registry fixtures and their captured and derived
counts; the four sandbox stages and four personas; any production route, template, analyzer, or sync path; and every
asserted row count in `cmd/server/sandbox_test.go` except `games`, which the showcase's own past games move by a stated
amount.

**Done when.**

- `node scripts/phone-audit.mjs` prints the same success line and check count as it does before the extraction, and
  fails on the same inputs.
- `mise run phone-review -- --fixture research-crowded` prints JSON with five bars, five weekly lines, weather on every
  bar including one indoor game, both defense badges, populated correlated rows, and opponent-defense bars, with zero
  page overflow at 360, 412, and 448 CSS pixels, and writes a PNG.
- The showcase rows survive a reset and all four stages.
- The audit fails when a research rule the view meets today is broken.
- `--reuse` against a dev server fails, and against a sandbox server built from another revision it fails unless
  `--allow-stale` is passed.

## Context

The browser tooling lives in one file. `scripts/phone-audit.mjs` (728 lines, ESM, no `package.json`, Node globals only)
holds three concerns mixed together:

- **Sandbox lifecycle:** `findChrome`, `freePort`, `waitForHealth`, `startSandbox` (a `go build` into a temp work dir
  under `tmp/`, then `spawn` with `SUNDAY_SANDBOX=1`), `CookieClient`, and the `/dev/login` sign-in.
- **Browser plumbing:** `class CDP` over the global `WebSocket`, `launchChrome` (headless Chrome with a free port and a
  temp user-data dir, `Network.setBlockedURLs` for every `https://` and `espncdn.com` URL), `evaluate`, `navigate` (load
  event, fonts, two animation frames, a 40 ms settle), and the device metrics override.
- **Audit logic:** `discoverRoutes` (sign in as Ada, scrape four IDs from HTML, then 14 hardcoded routes, two of which
  carry `pickBoard` or `signals` flags), `measureExpression` (one hand-built page expression that sets
  `document.documentElement.dataset.theme` and returns overflow plus optional blocks), and `validateMeasurement`.

There is no screenshot, click, scroll, or input dispatch, no signal handler, no per-call CDP timeout, and no ownership
check on the Chrome debugging port. A same-file refactor that drops a route flag still counts a check and reports a
pass.

The data layer is `internal/sandbox`. `sandbox.Week9` builds a fail-closed registry of 212 replayed responses (53 per
stage, 189 captured and 23 derived) that `internal/sandbox/sandbox_test.go` counts exactly. `rebuildMorning` in
`cmd/server/sandbox.go` clears every disposable table (`internal/sandbox/reset.go`), runs the real refresh through the
replay transport, calls `sandbox.SeedScenario` and `sandbox.SeedHistory` (direct writes for weeks 5–8), then syncs the
featured game's props. Boot, reset, and every stage change funnel through `rebuildMorning`, so anything seeded at its
end is present in all of them.

The research page is a pure store read (`internal/web/research.go` `researchPlayer`, `internal/research.LoadPlayer`).
Its inputs decide what a showcase must write:

- Bars come from `player_gamelogs.stats_json` and `games_json` (`espn.GameLogEntry`: `eventId`, `week`, `opponent`,
  `atVs`, `result`, `score`), falling back to `nflverse_player_weeks`.
- A bar's weather, logos, and own line need a `games` row for that entry (`eventId`, else a week and team-pair match),
  then `odds` or `historical_lines` for that game, market, and player.
- Correlated rows align `nflverse_player_weeks` to bars by week number and opponent.
- Overall and position defense badges, usage tiles, and the opponent-defense chart need a fresh `sync_state` row for
  `nflverse:season:<year>` and `nflverse_team_weeks` plus `nflverse_player_weeks` rows at the exact stored position.
- The market strip is the union of `stats_json` market keys and nflverse-supported markets with non-zero values.

Today the sandbox page shows one bar because `player_gamelogs` is empty on a fresh morning and every nflverse player
fixture holds week 9 rows only. `historical_lines` is empty as well: the sandbox archives game lines only, never props,
and the archive backfill marker is already set before `SeedHistory` runs. Week 9's own rows come from replayed weather
and the five prop boards.

Two facts the proposal states loosely, settled here:

- **Defense ranks are not missing from the fixtures.** `stats_team_week_2026.csv` holds weeks 1–10 for all 32 teams, and
  the sandbox records a fresh `nflverse:season:2026` sync row, so the inputs exist. Whether the badges render depends on
  gates in `internal/analyzer/signals.go`: a stale sync row, an empty bar opponent, an unmatched stored position, or a
  team with no current-week game all zero them. The showcase must assert the badges render rather than assume it.
- **A single player's past games cannot mix indoor and outdoor.** `historyGamesForWeek` repeats the same three matchups
  (NYJ@KC outdoor, WSH@LAR indoor, NE@GB outdoor) in weeks 5–8, so a player's four prior bars share one venue. The
  showcase therefore seeds its own past games.

### Before

```mermaid
flowchart LR
  AUDIT["scripts/phone-audit.mjs<br/>728 lines, one file"] --> BUILD["go build + spawn sandbox<br/>temp work dir"]
  AUDIT --> CHROME["launchChrome<br/>free port, no ownership check"]
  AUDIT --> EXPR["measureExpression<br/>theme + overflow + pickBoard/signals"]
  AUDIT --> VALID["validateMeasurement<br/>mutates failures"]
  EXPR --> PAGE["page DOM"]
  SEED["rebuildMorning"] --> REPLAY["registry replay<br/>212 fixtures"]
  SEED --> HIST["SeedHistory<br/>weeks 5-8 direct writes"]
```

## Approach

### After

```mermaid
flowchart LR
  HARNESS["phone-harness.mjs<br/>sandbox, login, Chrome,<br/>measure, act, capture"]
  AUDIT["phone-audit.mjs<br/>same 14 routes and checks"] --> HARNESS
  REVIEW["phone-review.mjs<br/>one screen, PNG + JSON"] --> HARNESS
  HARNESS --> INFO["GET /dev/sandbox/info<br/>stage, personas, build, fixtures"]
  HARNESS --> SANDBOX["offline sandbox"]
  SANDBOX --> SEED["rebuildMorning"]
  SEED --> SHOW["sandbox.SeedResearchShowcase<br/>derived rows"]
  INFO --> NAMES["fixture name -> path + provenance"]
```

The harness owns every moving part and exports them:

- `VIEWPORTS` (`compact` 360×800, `reference` 412×915, `large` 448×997), `THEMES`, and one `rowLimit(width)` helper that
  replaces the duplicated 412 threshold switch.
- `findChrome`, `startSandbox`, `CookieClient`, `signIn`, `launchChrome`, `openPage` (device metrics plus cookie
  transfer), `navigate`, `setTheme`, `measure`, `validate`, `clipRect`, `screenshot`, `act`, and `stopAll`.
- Each route declares the measurement blocks it expects (`pickBoard`, `signals`, later `research`). `measure` returns
  one object per declared block plus the common overflow fields, and a missing or empty declared block is a failure, so
  dropping a flag can no longer pass silently.

Three hardening changes come with the extraction and must not alter the audit's success path:

- Chrome is launched with `--remote-debugging-port=0` and the harness reads `DevToolsActivePort` from the temp user-data
  dir, so a caller can never attach to another caller's browser.
- `CDP.send` gets a per-call timeout and rejects pending calls when the socket closes.
- The harness registers `SIGINT` and `SIGTERM` handlers that kill the sandbox and Chrome and remove both temp dirs, and
  `stopAll` is safe to call twice.

The page expression stays a template string constant inside the harness. It must not be converted to a serialized
function: its inner regexes rely on the current double escaping.

### The review command

```sh
mise run phone-review -- --fixture <name> | --route <path>
  [--viewport compact|reference|large] [--theme <id>]
  [--act <kind>:<target>]... [--clip <selector>]
  [--out <path>] [--reuse <url>] [--allow-stale]
```

- `--act` kinds are `scroll:<selector|y|top|bottom>`, `click:<selector>`, and `wait:<ms>`, applied in order. The
  measurement always records `scrollY` so document-absolute metrics stay comparable.
- Default output is a PNG at `tmp/phone-review/<screen>-<viewport>-<theme>.png` and one JSON object on stdout; the human
  summary goes to stderr.
- JSON shape:

```json
{
  "screen": "research-crowded",
  "url": "/build/players/…",
  "viewport": "reference",
  "theme": "paper-turf",
  "actions": [],
  "stage": "morning",
  "build": {"revision": "…", "modified": false},
  "data": {"provenance": "derived", "note": "…"},
  "measurements": {"overflow": 0, "research": {}},
  "clip": {"selector": "[data-player-chart-card]", "rect": {}},
  "png": "tmp/phone-review/research-crowded-reference-paper-turf.png"
}
```

- A fresh run builds first and exits non-zero with the build output on a build error, so a screenshot can never show a
  stale binary by accident.

```mermaid
sequenceDiagram
  participant R as phone-review
  participant H as harness
  participant S as sandbox server
  participant C as headless Chrome
  R->>H: startSandbox() or reuse(url)
  H->>S: GET /dev/sandbox/info
  S-->>H: mode, stage, build, fixtures
  H->>S: POST /dev/login (Ada)
  H->>C: launchChrome, openPage(viewport, cookies)
  H->>C: navigate(fixture path), setTheme(theme)
  H->>C: act(...), measure(), clipRect(selector)
  H->>C: Page.captureScreenshot(clip)
  C-->>R: PNG bytes
  R-->>R: print JSON, stopAll()
```

Reuse rules, all enforced from `/dev/sandbox/info`:

- The server must answer that route, which only a sandbox or clone server mounts; a dev server fails with "not a sandbox
  server".
- The stage must be `morning`, so a page-load refresh or a stage switch cannot rewrite data under the caller. A reused
  server reports its stage in the JSON either way.
- The server's `vcs.revision` from `runtime/debug.ReadBuildInfo` must equal `git rev-parse HEAD`, unless `--allow-stale`
  is passed. A dirty tree prints `build.modified` and `freshness: "unverified"` without failing.

Remote images stay blocked (`https://*`, `*espncdn.com*`) so measurements and screenshots are identical on every run.
Screenshots therefore show initials fallbacks instead of portraits, and the guide says so.

### Fixture names and the sandbox info route

`GET /dev/sandbox/info` is mounted with the other sandbox routes in `cmd/server/sandbox.go`, answers only in sandbox
mode, and returns:

```json
{
  "mode": "sandbox",
  "stage": "morning",
  "clock": "2026-11-08T13:00:00Z",
  "personas": [{"id": "ada", "email": "ada@sandbox.test", "name": "Ada"}],
  "build": {"revision": "…", "modified": true, "goVersion": "…"},
  "fixtures": {
    "research-crowded": {"path": "/build/players/…?market=REC_YDS&line=74.5", "provenance": "derived", "note": "…"}
  }
}
```

Fixture names, paths, provenance, and notes come from the showcase package, so athlete IDs exist in one place. The route
is added to the list of sandbox routes that must 404 outside sandbox mode in `cmd/server/sandbox_test.go`. Until the
showcase ships, `fixtures` is an empty object and the command works with `--route`.

### The seeded showcase

`sandbox.SeedResearchShowcase(ctx, store)` runs as the last step of `rebuildMorning`, after `SeedHistory` and the
featured props sync, so boot, reset, and every stage carry it. It writes through existing store methods only:

| Rows | Store method | Why |
| --- | --- | --- |
| 4 past `games` (weeks 5–8, mixed indoor and outdoor, weather set) | `UpsertGame`, `SetGameWeather` | one past game per bar with a real team pair and venue |
| `player_gamelogs` for both athletes | `UpsertPlayerGameLog` | five bars; the wide athlete carries many `stats_json` market keys |
| 5 `historical_lines` rows per athlete | `UpsertHistoricalLines` | a moving weekly line on every bar, with dk and fd lines |
| `roster_players` for both athletes | `UpsertRosterPlayers` | name, team, position, jersey |
| `nflverse_player_weeks` for the athlete, 5 weeks | `UpsertNFLversePlayerWeeks` | correlated rows aligned by week and opponent |
| `nflverse_player_weeks` for opposing position players, 5 weeks | `UpsertNFLversePlayerWeeks` | position ranks and the opponent-defense last-five chart |

Constraints the seeder must respect:

- **No new `games` rows beyond the showcase's own four.** The `games` assertion in `cmd/server/sandbox_test.go` moves
  from 27 to 31 and no other asserted count may move. Week rows for 5–8 already exist; the seeder resolves them rather
  than creating weeks.
- **No `odds`, `api_responses`, `api_bodies`, or `sync_state` writes.** The fixture path carries `market` and `line`, so
  the comparison line needs no odds row, and freshness and archive assertions stay untouched.
- **Chart entries use the showcase game IDs as `eventId`**, with `week` and `opponent` matching the
  `nflverse_player_weeks` rows, so bars, weather, own lines, and correlated rows align.
- **Stored positions match exactly.** Position ranks and the opponent-defense query compare `position` literally, so the
  roster position and the nflverse position must be the same string.
- **The fifth bar is the athlete's real week 9 game**, so the header matchup, opponent badges, and opponent-defense
  chart have a current-week opponent.
- **Bar results cover over, under, and push.** One bar's stat equals its own line exactly.
- **Provenance is `derived` with a note**, declared next to the fixture name and printed by the review JSON.

Registry fixture counts, the four stages, the four personas, and the weekly replay are untouched.

### Research measurements and checks

The harness gains a `research` measurement block for `#research-player`:

| Selector | Measurement |
| --- | --- |
| `#research-player` | present |
| `[data-player-chart-card]` | document top, `data-chart-dense`, `data-chart-hide-results` |
| `[data-player-chart-scroll]` | `clientWidth`, `scrollWidth`, computed `overflow-x` |
| `[data-bar-inspect]` | count, each bar's width and height |
| `[data-own-line-tick]` | count |
| `[data-bar-weather]` | count and text per bar |
| `[data-correlated-stat]` | count and each row's height |
| `nav.ui-strip[aria-label="Markets"]` | `clientWidth`, `scrollWidth`, `data-strip-scrollable`, chip count, chip heights, and whether an `[aria-current="true"]` chip exists |
| `[data-beat-own-line]` | text |
| `[data-opp-defense-chart]` | present, bar count |
| `.ui-identity-wrap` inside the sheet | clipped names, as the pick board block already measures |
| every text node in the sheet | minimum computed font size |

The audit adds one route per fixture, taken from `/dev/sandbox/info`, and checks only rules that both the proposal and
`docs/concepts/phone-ui.md` already state and that the hard layout satisfies today:

- no page-level horizontal overflow at 360, 412, and 448;
- the chart and the market strip scroll inside their own containers while the page does not;
- correlated rows and market chips stay within the row budget from `rowLimit(width)`: 64px at 412 and 448, 80px at 360;
- no clipped primary identity in the sheet;
- no text below 11px.

A rule the crowded layout breaks today is recorded as a follow-up in the phase handoff, not encoded as a check: fixing
it would mean a production template change, which this change excludes. The success line keeps its format; its counts
grow from 84 checks over 14 routes to 96 over 16.

### Rejected options

- **A route and clip flag on the audit only.** Two measurement paths would drift, and the audit would keep one giant
  file.
- **A browser-automation dependency.** The audit already speaks CDP with no dependency.
- **New replayed provider fixtures for the showcase.** The sandbox never requests prior-week props, so weekly prop lines
  can only be seeded rows, and one mechanism is simpler than two.
- **A fifth stage.** `Stages()`, the state store, `PlanFor`, and `DeriveScoreboard` all treat the stage list as closed.

## Verification

Standard: `go generate ./...`, `go test -short ./...`, `golangci-lint run ./...`.

- **Audit parity:** after the extraction, `node scripts/phone-audit.mjs` prints
  `phone-audit: 84 checks passed across 14 routes, 3 viewports, and themes paper-turf, almanac`, and `--all-themes`
  still runs five themes. Introduce a deliberate overflow in a scratch branch and confirm both the old and new audit
  fail with the same message.
- **Review, fresh:** `mise run phone-review -- --fixture research-crowded --viewport reference` writes a PNG and prints
  JSON with five bars, five own-line ticks, five bar weather labels, both defense badges, correlated rows, and
  opponent-defense bars, and `measurements.overflow` at 0 for all three viewports. Break the build and confirm a
  non-zero exit with the compiler output.
- **Review, wide markets:** `--fixture research-wide-markets` reports a market strip whose `scrollWidth` exceeds its
  `clientWidth`, carries `data-strip-scrollable`, and has an active chip.
- **Reuse:** against `SUNDAY_SANDBOX=1` on a free port it succeeds and prints the build stamp; against `mise run dev` it
  exits with "not a sandbox server"; against a server built from another commit it exits unless `--allow-stale`; against
  a server in another stage it exits.
- **Showcase survival:** a `cmd/server/sandbox_test.go` case boots, resets, then selects each of the four stages, and
  after each step requests both fixture paths and asserts the hooks above, plus that `api_responses` stays 55,
  `api_bodies` 15, `weeks` 5, `groups` 5, `slips` 5, `legs` 30, and `sync_state` keeps its exact key list.
- **Registry untouched:** `TestWeek9RegistryPreloadsEveryResponse` still expects 212 fixtures, 189 captured, 23 derived,
  and 53 per stage.
- **New gate:** remove the `overflow-x-auto` container from the chart in a scratch branch and confirm the audit fails on
  the research route.

## Risks

- **A silent audit pass.** A dropped route flag still counted as a check would hide a regression, and the audit is not
  in CI. Declared measurement blocks turn that into a failure, and parity is proven by the check count and report line.
- **Misaligned showcase rows.** A mismatched week, opponent, position, or event ID produces a plausible page with empty
  rows instead of an error. The boot test asserts the rendered hooks, not just the seeded rows.
- **Count drift.** A careless seeder could disturb asserted row counts or the registry. Only `games` may move, and the
  design names the new number.
- **Leaks on interrupt.** Without signal handling a Ctrl-C'd review leaves a sandbox server, a Chrome process, and two
  temp dirs. Handlers and idempotent `stopAll` cover it.
- **A reused server rewriting data.** Page-load refreshes and stage switches can change rows mid-review. Reuse refuses
  any stage but `morning`.
- **Platform and version.** The repo pins no Node version, while the harness needs global `WebSocket`,
  `Headers.getSetCookie`, and `AbortSignal.timeout`. The harness states the minimum and fails with a clear message when
  one is missing; the guide repeats it.
- **A gate that locks in a cramped layout.** Encoding a budget the view already breaks would freeze the problem in
  place. Only satisfied rules become checks; the rest become follow-ups.
- **Screenshots without remote images.** Blocked URLs keep runs deterministic but leave portraits as initials.
  Documented rather than worked around.

## TODO

### Phase 1: Extract the shared harness

Complexity: medium (one file splits into a module and a caller, and the measurement expression's escaping and implicit
waits must survive unchanged)

Risk: medium (this rewrites the only automated phone gate, and its checks are not covered by Go tests)

- [x] Create `scripts/phone-harness.mjs` with the exports listed in Approach, moving the sandbox lifecycle, cookie
      client, CDP client, Chrome launch, navigation, theme setting, page expression, and validation out of
      `scripts/phone-audit.mjs` unchanged in behavior, plus `clipRect`, `screenshot`, `act`, and `stopAll`, declared
      measurement blocks, `--remote-debugging-port=0` with `DevToolsActivePort`, per-call CDP timeouts with close
      handling, and `SIGINT`/`SIGTERM` cleanup. Rewrite `scripts/phone-audit.mjs` to import it with the same 14 routes,
      thresholds, and report lines, and prove parity with the audit success line, the check count, and `--all-themes`.

### Phase 2: Add the review command and the sandbox info route

Complexity: medium (a new CLI, a new sandbox-only route, and a reuse policy that has to be airtight about provider
credits)

Risk: medium (a new route must stay off outside sandbox mode, guarded by the existing 404 tests and a build stamp that
must not be trusted blindly)

- [x] Add sandbox-only `GET /dev/sandbox/info` in `cmd/server/sandbox.go` returning mode, stage, clock, personas, the
      build stamp from `runtime/debug.ReadBuildInfo`, and a `fixtures` object sourced from the showcase package (empty
      until Phase 3), and add the route to the outside-sandbox 404 test in `cmd/server/sandbox_test.go`.
- [x] Add `scripts/phone-review.mjs` and the `phone-review` mise task with the flags, JSON shape, fresh-build default,
      and reuse rules from Approach, then document the command, the Node minimum, the blocked remote images, and the
      reuse rules in `docs/guides/local-dev.md` and name it beside the audit in the Enforcement section of
      `docs/concepts/phone-ui.md`.

### Phase 3: Seed the research showcase

Complexity: high (the seeder must satisfy cross-package alignment rules in `internal/research` and `internal/analyzer`,
where a wrong week, opponent, position, or event ID fails silently)

Risk: medium (blast radius is sandbox mode only, with strong boot and count tests, but a mistake reads as a plausible
page with empty rows)

- [x] Add `internal/sandbox/showcase.go` with two named fixtures (`research-crowded`, `research-wide-markets`), their
      athlete IDs, paths, and derived provenance notes, and `SeedResearchShowcase` writing the rows in the Approach
      table through existing store methods; call it as the last step of `rebuildMorning` so boot, reset, and every stage
      carry it; keep the registry, stages, personas, and every asserted count unchanged except `games` (27 to 31,
      updated in `cmd/server/sandbox_test.go`), and describe the seeded showcase and its provenance in
      `docs/reference/sandbox-replay.md`.
- [x] Add a boot test in `cmd/server/sandbox_test.go` that requests both fixture paths after boot, after a reset, and
      after each of the four stages, asserting five bars, five own-line ticks, bar weather including one indoor game,
      both defense badges, correlated rows, opponent-defense bars, a scrolling market strip with an active chip for the
      wide fixture, and the counts that must not move.

### Phase 4: Add research geometry checks to the audit

Complexity: medium (new selectors and rules on top of the shared measurement, with a judgment call about which rules the
view meets today)

Risk: medium (the audit is the gate and is not in CI, so a wrong selector either passes vacuously or blocks a valid
layout)

- [x] Add the `research` measurement block to `scripts/phone-harness.mjs` and two audit routes taken from
      `/dev/sandbox/info`, encode the checks listed in Approach for rules the crowded layout satisfies today, record any
      rule it violates as a follow-up in the handoff instead of a check, and update the Enforcement section of
      `docs/concepts/phone-ui.md` to name the research routes and the row budgets they hold.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
