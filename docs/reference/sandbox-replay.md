---
id: sandbox-replay
title: Sandbox replay
type: reference
summary: The fail-closed HTTP transport and named week 9 response registry behind the local Sunday sandbox, including its fixtures, empty fallbacks, review scenarios, provenance, startup, stages, reset, and seeded people.
tags: [sandbox, replay, fixtures, fallbacks, testing, espn, weather, parlay-api, nflverse, provenance, offline, startup, clock, reset, seeding, personas, stages, grading, research, showcase, phone-review]
---

# Sandbox replay

`internal/sandbox` replays saved provider responses through the ordinary ESPN, Open-Meteo, Parlay API, and nflverse
clients. It has two parts: an `http.RoundTripper` that answers only registered requests, and a registry that preloads
the week 9 response files.

## Fail-closed transport

`NewTransport(registry, stage)` returns an `http.RoundTripper`. The ingest clients keep their normal constructors; only
their `*http.Client` changes.

- A request matches on method, host, path, stage, and normalized query. Query parameters are sorted, and credential
  parameters (`apiKey`, `token`, `access_token`, in any capitalization or `-`/`_` spelling) are ignored. The synthetic
  key passed to `odds.NewClient` therefore never has to match the key in a capture.
- The transport has no base transport and no network fallback. An unregistered request returns `sandbox.ErrNoResponse`
  with the method, credential-free URL, and stage. Missing files, duplicate requests, and incomplete fixtures fail
  `NewRegistry` before startup. The registry may also hold fallbacks for optional research surfaces; a fallback answers
  only when no exact fixture matches, and its response carries `X-Sandbox-Replay: empty`.
- Responses carry the saved status, headers, and body bytes. Each call gets a fresh body reader, so the transport is
  safe for the concurrent source goroutines.
- Nothing in the transport touches the response archive. The sandbox client's transport is the replay transport, not an
  `archive.Transport` wrapper, so replayed HTTP calls never enter `api_responses`. (Pre-kickoff archive rows for the
  Record Book are seeded separately by `SeedHistory`; see
  [Record Book history and archive seeding](#record-book-history-and-archive-seeding).)

`SetStage` switches the snapshot set for later requests. Four stages are registered: `morning`, `early-loss`,
`all-clear`, and `sunday-complete`. Each stage has a complete response set, including its own scoreboard snapshot and
the supporting lines, props, and forecasts that are due at its clock.

## Server startup

`SUNDAY_SANDBOX=1` makes `cmd/server` build `sandbox.Week9` from the checkout root before it mounts any route. One
`http.Client` with the replay transport becomes the transport for the ordinary ESPN, weather, Parlay API, and nflverse
clients. The Parlay API client gets a synthetic key and no fallback provider, so a real key from `.env` is never passed.
Sandbox mode also skips Google provider construction and forces the dev sign-in form.

A fresh sandbox database runs `refresh.Service.RunOnce` before the server listens: the scoreboard first, then the
weather, lines, and nflverse sources, all synchronously. Startup then writes a `morning` row with the scenario clock to
the sandbox-only `sandbox_state` table. A later boot reads that row, restores the stage and clock, and does not rebuild.
The schema migrations stay untouched and ordinary dev keeps its own database file; sandbox mode ignores `DB_PATH`. See
[Persistence](../concepts/persistence.md).

The sandbox scenario clock is `2026-11-08T13:00:00Z` on a first boot: the week 9 Sunday morning. Refresh, slips, and the
web handlers share it; auth cookies and SSE timers stay on real time. See [Data refresh](../concepts/data-refresh.md). A
later stage moves the same clock to its fixed instant.

## Stages

The controls page and `POST /dev/sandbox/stage` select one of four situations. Every stage rebuilds the morning baseline
first, so each control works from any previous state. It then sets the scenario clock and replay stage, saves that
state, finalizes the shared slip when the stage locks it, runs the real refresh synchronously, records the manifest's
scripted manual grades through `slips.Service.SetLegResult`, and runs `sandbox.SeedStageSnapshots` to seed multi-point
`live_prob_snapshots` progressions for `early-loss`, `all-clear`, and `sunday-complete` (clearing them for `morning`).
It never infers a grade from a score or writes a result column directly.

| Stage | Clock | Visible state |
| --- | --- | --- |
| `morning` | `2026-11-08T13:00:00Z` | Full scheduled week, open slip, six pending picks. |
| `early-loss` | `2026-11-08T15:30:00Z` | Madrid game live at Atlanta 17, Cincinnati 31 (Q3 linescores); Thursday final; other games scheduled; slip locked; Ada's Bengals ML scripted `LOST`; other five picks pending; slip `LOST`. |
| `all-clear` | `2026-11-09T05:00:00Z` | Every Thursday and Sunday game final with real scores; Monday night upcoming; slip locked; all six picks scripted `WON`; slip `WON`. |
| `sunday-complete` | `2026-11-10T04:30:00Z` | Every Sunday and Monday game final with real scores; slip locked; all six picks scripted `WON`. |

The scripted picks (`CIN ML`, `KC -9.5`, `GB ML`, `LAR -4.5`, `Under 52.5` CIN/ATL, `Over 44.5` GB/NE) all align with
the real Week 9 final results at `all-clear` and `sunday-complete`. `early-loss` still scripts `LegAdaBengalsML` as
`LOST` via `slips.Service.SetLegResult` to demonstrate a settled lost slip while later games remain pending.

A stage change removes and recreates the seeded people, so the handler reissues the same browser's real session and
group cookies. The route answers `HX-Refresh`, and the controller publishes the normal week and slip signals after the
writes commit. A page-load refresh and a stage change share one mutex, so a pass that began earlier finishes before the
chosen stage and cannot put morning data back.

## Review scenarios

`GET /dev/sandbox/info` requires a signed-in session (it answers 401 otherwise) and returns `mode`, `stage`, `clock`,
`personas`, `build`, `fixtures`, `scenarios`, and `active`. Each persona carries its `groups` scopes with resolved
`scope`, `groupId`, `groupName`, and a `default` flag for the group it signs into. `fixtures` is unchanged and still
carries the two named research showcase fixtures. `active` carries the request's signed-in persona and active group:
`persona` (empty if the user is not a seeded persona), `groupId`, and `groupName`.

`scenarios` is the phone-review catalog from `internal/sandbox/review.go`. Declarations carry no row IDs. Each names
`id`, `stage`, `persona` (empty when signed out), `group` (`sunday-sandbox` for the shared group or `me` for a solo
group, empty when signed out), `target` (resolver name), `blocks` (measurement blocks: `pickBoard`, `signals`,
`research`, and `layout`, which every scenario declares), `actions` (optional harness actions), and `provenance` and
`note` (copied from the showcase fixture for the two research scenarios). Resolving fills `groupId`, `groupName`, and
`path` from the current stage's seed and store for every declaration on each request; the declared `stage` stays on the
scenario so a caller can find a scenario's stage before switching to it. A target that cannot resolve makes the info
route answer 500 naming the scenario, so a data change cannot shrink the review set quietly. The catalog is ordered by
stage, then persona and group, so a caller that walks it in order rebuilds each stage once.

| Target | Resolves to |
| --- | --- |
| `week` | `/groups/{groupId}/week` for the declared group |
| `slip:current` | the declared group's current-week slip, whose state follows the stage |
| `slip:history-won`, `slip:history-lost` | a prior-week graded slip in the declared group with that result |
| `slip:draft` | `/slips/draft`, the solo draft slip a one-member group gets |
| `pick-slate`, `pick-detail`, `signals` | the current slip's pick views, with the featured game for detail and `sig=good_price` for signals |
| `live`, `record`, `recap`, `pickem`, `bankroll`, `groups`, `build`, `login` | the fixed `/<target>` path (`profile` maps to `/me`, `grading-guide` maps to `/docs/grading`) |
| `research:crowded`, `research:wide` | the named showcase fixture paths |
| `share` | the current slip's `/s/{token}`, creating the share token if needed |

| Scenario | Stage | Persona | Group | Target |
| --- | --- | --- | --- | --- |
| `week-shared` | `morning` | Ada | `sunday-sandbox` | `week` |
| `week-solo` | `morning` | Ada | `me` | `week` |
| `week-outsider` | `morning` | Dex | `me` | `week` |
| `slip-open` | `morning` | Ada | `sunday-sandbox` | `slip:current` |
| `slip-draft-solo` | `morning` | Ada | `me` | `slip:draft` |
| `pick-slate` | `morning` | Ada | `sunday-sandbox` | `pick-slate` |
| `pick-detail` | `morning` | Ada | `sunday-sandbox` | `pick-detail` |
| `signals` | `morning` | Ada | `sunday-sandbox` | `signals` |
| `pick-tray` | `morning` | Ada | `sunday-sandbox` | `pick-slate`, with actions that tap the dock and wait for the tray sheet |
| `groups`, `profile`, `bankroll`, `pickem`, `build`, `grading-guide` | `morning` | Ada | `sunday-sandbox` | fixed paths |
| `research-crowded`, `research-wide-markets` | `morning` | Ada | `sunday-sandbox` | `research:*` |
| `slip-history-won`, `slip-history-lost` | `morning` | Ada | `sunday-sandbox` | `slip:history-*` |
| `share-signed-out`, `login-signed-out` | `morning` | none | none | `share`, `login` |
| `live`, `slip-midgame` | `early-loss` | Ada | `sunday-sandbox` | `live`, `slip:current` |
| `record`, `recap`, `slip-settled-win` | `all-clear` | Ada | `sunday-sandbox` | fixed paths, `slip:current` |
| `slip-final` | `sunday-complete` | Ada | `sunday-sandbox` | `slip:current` |

The catalog covers the eighteen screens the audit checks plus states such as the solo week, history slips, signed-out
share and login pages, the live game, and settled slips. All 27 resolve under the four existing stages, personas, and
group scopes; states the sandbox cannot produce (a locked but ungraded populated slip, a persisted empty slip, a
populated solo slip) are not declared. `phone-review` applies a scenario's declared `actions` before any `--act` flags
and measures its declared `blocks`. Signed-out scenarios read the catalog through a signed-in session and then open
their page with no cookies. `/slips/{id}/tray` is an HTMX partial, so the `pick-tray` scenario opens the pick page and
taps the dock to review the tray sheet as it appears on a phone.

`phone-review` selects the state through these routes: `--scenario <id>` uses the catalog and its declared stage,
persona, and group; `--stage <id>`, `--persona <id>`, and `--group <sunday-sandbox|me>` override a `--route` or
`--fixture` review and are refused with `--scenario`. A `--persona` without `--group` defaults to that persona's own
default group scope from `personas[].groups`; a route or fixture review without a scenario measures `layout` by default.
Before each page open it posts `/dev/sandbox/stage` or `/dev/sandbox/persona` only when needed, switches the active
group with `POST /groups/switch` when it differs, and fails when `active` does not match the requested persona and group
id. The command prints the resolved scenario, stage, persona, group, and group id in its JSON and summary.
`--reuse <url>` accepts a running sandbox in any stage, still requires a sandbox server, and still refuses a stale build
unless `--allow-stale` is passed.

## In-app sandbox drawer

Every signed-in page in sandbox mode exposes the controls through a collapsible header drawer so you can switch stages
or personas in place without navigating to `/dev/sandbox`:

- **Layout seam (`internal/web/page.go`):** `web.Page.Sandbox` (`*web.SandboxChrome` with `StageLabel` and
  `PersonaName`) is populated via `web.Dependencies.SandboxChrome` in `cmd/server/main.go` only when `cfg.Sandbox` is
  true. Outside sandbox mode, `Page.Sandbox` is `nil` and no sandbox markup renders.
- **Header trigger and dialog (`web/templates/layout.html`, `web/static/app.js`):** When `.Sandbox` is non-nil, the
  sticky header renders `#sandbox-drawer-trigger` (icon-compact on narrow phones, `Stage · Persona` label at `sm:`) and
  `<dialog id="sandbox-drawer-dialog" class="leg-sheet">`. Clicking the trigger opens the bottom-sheet dialog and sends
  `HX-Get /dev/sandbox/drawer` into `#sandbox-drawer-body`.
- **Drawer partial (`GET /dev/sandbox/drawer`, `web/templates/partials.html`):** Mounted only inside
  `sandboxRuntime.MountRoutes` behind `RequireUser`, `Scope`, and `CSRF`, `GET /dev/sandbox/drawer` renders the
  `sandbox-drawer` partial (`Cache-Control: no-store`) with:
  - stage buttons grouped by phase (`Before game` for `morning`, `During game` for `early-loss`, `After games` for
    `all-clear` and `sunday-complete`) posting to `POST /dev/sandbox/stage`;
  - persona buttons (`Ada`, `Ben`, `Cleo`, `Dex`) posting to `POST /dev/sandbox/persona`, plus the shared outsider
    invite link (`/join/{token}`) when viewing Dex or when an invite token is active;
  - a Phone view toggle (`[data-sandbox-phone-toggle]`) that opens `/dev/sandbox/phone?to={current path}` and reads Web
    view inside the frame;
  - `Send reminders` (`POST /dev/sandbox/reminders`), `Reset to morning` (`POST /dev/sandbox/reset`), and a link to
    `/dev/sandbox`.

Because the stage, persona, and reset forms return `HX-Refresh: true`, triggering them from the drawer reloads the
current screen (`/record`, `/build`, `/slips/{id}`, etc.) in place with the updated cookies and scenario state.

## Phone view

`GET /dev/sandbox/phone` renders a bare shell around an iframe sized to 412 × 915 CSS pixels (the Pixel 8 reference
viewport; the toolbar also switches to the 360 × 800 compact floor, iPhone 15/16 393 × 852, Pixel 8/9/10 Pro XL 448 ×
997, and iPhone Pro Max 430 × 932) so the ordinary responsive layout renders at phone widths without CSS changes. The
shell has no app script or SSE stream of its own; the iframe loads the requested same-site `to` path using the shared
session cookies, so HTMX, dialogs, the tab bar, and the sandbox drawer behave exactly as they do in a browser. The
toolbar offers 1:1 (unscaled, the default) and Fit (scaled down to the window when needed, keeping the iframe's layout
viewport at 412 × 915) plus a Web view link that returns to the iframe's current path. `?to=` accepts only same-site
absolute paths and falls back to `/` for external, protocol-relative, or nested phone-view targets.

## Reset and seeded people

`POST /dev/sandbox/reset` is mounted only while `SUNDAY_SANDBOX=1` and is the same operation as the `morning` stage. It
sits inside the normal `RequireUser`, group scope, and HTMX CSRF checks, so it is an ordinary signed-in route. The
response asks HTMX to refresh the page.

One reset:

1. sets the scenario to the `morning` stage and saves that stage and clock;
2. clears every disposable table (`api_responses`, `api_bodies`, activity, wagers, `live_prob_snapshots`, legs,
   `leg_placement_snapshots`, slip members, slips, player research, player matches, `nflverse_player_weeks`,
   `nflverse_team_weeks`, `nflverse_player_aliases`, `nflverse_player_ids`, `historical_lines`, `odds_history`, odds,
   games, weeks, group members, groups, users, and `sync_state`) in one transaction and invalidates the in-memory
   `eval.ReportCache`;
3. clears the refresh service's in-memory failure backoff and runs the real morning ingest synchronously;
4. signs in three fixed `.test` personas through `auth.SignIn`, creates one shared group, and adds the other two through
   the normal invite join;
5. leaves a fourth persona in its own group as the outsider;
6. creates the shared slip with `Store.CreateSlip` and adds six named picks through `slips.Service.AddLeg`;
7. runs `sandbox.SeedHistory` to populate four prior completed weeks (Weeks 5–8) and pre-kickoff `api_responses`
   archives for Weeks 5–9;
8. syncs the featured game's prop board;
9. runs `sandbox.SeedResearchShowcase` to seed the derived research showcase rows described below;
10. publishes the final `week:{id}` and `slip:{id}` signals after every write commits, invalidates `replay.Cache`, and
    recomputes the in-memory `eval.ReportCache` from the seeded history.

The schema, the migration version, and the sandbox-only `sandbox_state` row survive. The seeded people are Ada
(`ada@sandbox.test`), Ben (`ben@sandbox.test`), and Cleo (`cleo@sandbox.test`) in the shared `Sunday Sandbox` group,
plus Dex (`dex@sandbox.test`) outside it. The `Week 9 Sandbox` slip stays `OPEN` with six `PENDING` legs, two per shared
person. Stages refer to people and legs by symbolic IDs, not the numeric row IDs a reset creates.

A reset removes and recreates the signed-in persona, so the handler reissues that browser's real session and group
cookies for the same persona. Any other signed-in identity is cleared and sent back to sign-in. A page-load refresh
starts at most one background pass and waits behind a reset, so a pass that began earlier cannot write after the fresh
morning. A failed rebuild answers 500 and leaves reset available to retry. Startup writes the stage row only after the
first full build succeeds, so a failed first boot retries instead of restoring a half-built sandbox.

## Record Book history and archive seeding

Because the replay transport bypasses `archive.Transport`, `internal/sandbox/history.go` (`SeedHistory`) seeds
pre-kickoff `api_responses` / `api_bodies` rows and completed prior-week data directly into SQLite during
`rebuildMorning` (right after `SeedScenario` and before `replay.Cache.InvalidateAll`). This lets `internal/replay`
compute the replay check, callout, book cut, leg `Price tag`, and `Process vs. Outcome` stamps through the normal
production replay path.

- **Prior completed weeks (Weeks 5–8):** `SeedHistory` creates four completed weeks (`2026`, regular season) with three
  final games per week (`NYJ @ KC`, `WSH @ LAR`, `NE @ GB`), one `GRADED` slip per week (`Week 5 Sandbox` through
  `Week 8 Sandbox`), and 6 decided legs per slip (8 decided legs per shared persona `Ada`, `Ben`, and `Cleo`, clearing
  `MinDecidedLegs` of 6). That gives `Sunday Sandbox` a `2-2-0` Record Book on `morning` boot and reset, and `3-2-0`
  once Week 9 settles as `WON` at `all-clear` or `sunday-complete`.
- **Quadrants, tags, votes, and wagers:** The four prior slips cover all four `Process vs. Outcome` quadrants
  (`Clean Hit` in Week 5, `Total Bailout` in Week 6, `Tough Beat` in Week 7, and `Book Donation` in Week 8), a
  sole-loser `Parlay Terrorist` loss on Cleo in Week 7, `leg_votes` exercising `Told You So` and `Fraud`, and personal
  `wagers` (with stakes, combined odds, optional boosts, and protection fees) exercising Dollar P/L on `/record` and
  `/record/members/{id}`.
- **Pre-kickoff archive seeding:** For each prior week (Weeks 5–8), `SeedHistory` calls `store.SaveAPIResponse` with
  `FetchedAt` set to `kickoff - 2h` for synthetic Pinnacle `odds:lines` and the 10 captured `espn:roster:{id}` fixtures
  from the registry. For the active Week 9, it archives `parlay-week-9-lines` (`odds:lines`) and the same 10
  `espn:roster:{id}` fixtures at `MorningTime()` (`2026-11-08T13:00:00Z`), strictly before the Sunday/Monday kickoffs
  referenced by the active slip. In total, 55 `api_responses` rows are seeded (`1` `odds:lines` + `10`
  `espn:roster:{id}` rows per week across Weeks 5–9).

## Research showcase

`internal/sandbox/showcase.go` defines the named phone-review fixtures and seeds the derived rows behind them.
`ShowcaseFixtures()` returns two entries, both with `Derived` provenance and a note that the review output prints:

| Fixture | Path | Provenance | What it shows |
| --- | --- | --- | --- |
| `research-crowded` | `/build/players/4362628?market=REC_YDS&line=74.5` | **Derived** | Ja'Marr Chase's five-bar receiving chart with weather on every bar (including indoor games), moving weekly own lines, defense badges, correlated usage rows, and opponent-defense bars. |
| `research-wide-markets` | `/build/players/4239993?market=REC_YDS&line=74.5` | **Derived** | Tee Higgins's comparable five-bar page with all 23 canonical player prop market keys in the game log, so the market strip scrolls at phone widths and has an active chip. |

`SeedResearchShowcase(ctx, store)` runs as the last step of `rebuildMorning`, after `SeedHistory` and the featured props
sync, so boot, reset, and every stage carry it. It writes only through existing store methods:

- four final `games` rows for Weeks 5–8 involving Cincinnati (Weeks 5, 6, and 8 outdoor with weather; Week 7 indoor),
  which move the asserted `games` count from 27 to 31 while the Week 9 slate stays unchanged;
- `roster_players` for both receivers at the stored position `WR`;
- `player_gamelogs` with five most-recent-first entries pointing at the showcase game IDs and the featured Week 9 game;
- five `historical_lines` rows per receiver for `REC_YDS`, with both DraftKings and FanDuel lines, so every bar has a
  weekly own line (one bar equals its line to exercise a push);
- five weekly `nflverse_player_weeks` rows per receiver aligned by week and opponent with the game log, plus five
  opponent receiver weeks facing Atlanta, supplying correlated usage rows, defense ranks, and the opponent-defense
  last-five chart.

The showcase writes no `odds`, `api_responses`, `api_bodies`, or `sync_state` rows and leaves the 212 registry fixtures,
four stages, and four personas untouched. Its fixture names, paths, provenance, and notes come from
`ShowcaseFixtures()`, which `GET /dev/sandbox/info` returns to the phone review command.

## Week 9 registry

`sandbox.Week9(fsys)` preloads every fixture from an `fs.FS` rooted at the repository, so the registry references the
saved source files instead of copying large bodies. The morning set is the full scheduled slate, game lines, every
outdoor forecast, lazy prop boards across five representative Week 9 games (the featured game plus four early, late, and
primetime games), and the research answers those boards need: all 10 team rosters, all 5 game summaries, and the 16
player game logs behind them. Each later stage reuses those supporting files with its stage name and swaps in a
same-week scoreboard snapshot, so lines, props, and due forecasts still replay at that stage's clock.

| Fixture | Request | File | Provenance |
| --- | --- | --- | --- |
| `espn-week-9-scoreboard` | `GET site.api.espn.com/.../scoreboard` | in-memory via `DeriveScoreboard` | **Derived** from `scoreboard_week9_final.json` at `MorningTime`: all 15 games scheduled. |
| `espn-week-9-scoreboard-early-loss` | `GET site.api.espn.com/.../scoreboard` | in-memory via `DeriveScoreboard` | **Derived** from `scoreboard_week9_final.json` at `EarlyLossTime`: Madrid game live at ATL 17, CIN 31 (Q3). |
| `espn-week-9-scoreboard-all-clear` | `GET site.api.espn.com/.../scoreboard` | in-memory via `DeriveScoreboard` | **Derived** from `scoreboard_week9_final.json` at `AllClearTime`: Thursday and Sunday games final; Monday scheduled. |
| `espn-week-9-scoreboard-sunday-complete` | `GET site.api.espn.com/.../scoreboard` | `internal/ingest/espn/testdata/scoreboard_week9_final.json` | Captured from ESPN for completed 2026 Week 9 (15 final games, unedited). |
| `parlay-week-9-events` | `GET parlay-api.com/.../events` | `internal/ingest/odds/testdata/events_nfl.json` | Captured from The Odds API 2026-11-07; Parlay API serves the same shape. |
| `parlay-week-9-lines` | `GET parlay-api.com/.../odds?regions=us&markets=h2h,spreads,totals...` | `internal/ingest/odds/testdata/odds_nfl.json` | Captured from The Odds API 2026-11-07; same shape. |
| `parlay-week-9-featured-props` | `GET parlay-api.com/.../props?eventId=dc56d980...&markets=...` | `internal/ingest/odds/testdata/props_sample.json` | **Derived.** Hand-built Parlay API props shape for the featured game. |
| `parlay-week-9-props-{401873045,401873043,401873049,401873050}` | `GET parlay-api.com/.../props?eventId=...&markets=...` | `internal/ingest/odds/testdata/props_{gameID}.json` | **Derived.** Parlay API `/props` boards grounded in real Week 9 rosters and boxscores. |
| `nflverse-players` | `GET github.com/.../players/players.csv` | `internal/ingest/nflverse/testdata/players.csv` | Captured 2026-11-15, trimmed to week 9 players plus edge-case rows. |
| `nflverse-week-9-team-stats` | `GET github.com/.../stats_team/stats_team_week_2026.csv` | `internal/ingest/nflverse/testdata/stats_team_week_2026.csv` | Captured 2026-11-15, unedited. |
| `nflverse-week-9-player-stats` | `GET github.com/.../stats_player/stats_player_week_2026.csv` | `internal/ingest/nflverse/testdata/stats_player_week_2026.csv` | Captured 2026-11-15, trimmed to week 9 rows. |
| `nflverse-week-9-snap-counts` | `GET github.com/.../snap_counts/snap_counts_2026.csv` | `internal/ingest/nflverse/testdata/snap_counts_2026.csv` | Captured 2026-11-15, trimmed to week 9 rows. |
| `espn-featured-home-roster` / `espn-featured-away-roster` / `espn-roster-{kc,nyj,lar,wsh,gb,ne,tb,chi}` | `GET site.api.espn.com/.../teams/{id}/roster` | `internal/ingest/espn/testdata/roster_*.json` | Captured from ESPN for the 10 teams across the 5 covered Week 9 games. |
| `espn-week-9-featured-summary` / `espn-week-9-summary-{401873045,401873043,401873049,401873050}` | `GET site.api.espn.com/.../summary?event=...` | `internal/ingest/espn/testdata/summary_*.json` | Captured from ESPN for the 5 covered Week 9 games. |
| `espn-gamelog-{16 athletes}` | `GET site.web.api.espn.com/.../athletes/{id}/gamelog` | `internal/ingest/espn/testdata/gamelog_*.json` | Captured from ESPN for 16 players across the 5 covered prop boards. |
| `weather-lumen` | Open-Meteo Lumen Field, `2026-11-08T21:00`–`23:00` | `internal/ingest/weather/testdata/forecast_lumen.json` | Captured 2026-11-07. |
| `weather-{arrowhead,hard-rock,lincoln-financial,northwest,bank-of-america,sofi,gillette,levis,soldier}` | Open-Meteo archive for each Week 9 outdoor kickoff window | `internal/ingest/weather/testdata/forecast_*.json` | Captured from Open-Meteo archive API, unedited. |

The four indoor week 9 venues need no forecast. `forecast_highmark.json` remains a weather-client fixture, but the week
9 sandbox does not register it because Buffalo plays at U.S. Bank Stadium, an indoor venue. The registry holds 212
fixtures: the 53 morning responses plus a 53-response set for each of the three later stages (189 captured and 23
derived).

Five Week 9 games (`401873038` featured, plus `401873045`, `401873043`, `401873049`, and `401873050`) have full prop
boards, both team rosters (10 teams total), ESPN game summaries with injury reports (5 games total), and last-5 player
game logs (16 athletes across those prop boards). Opening any of those games resolves real players, injury reports, and
game logs instead of showing empty states. On the featured game (`401873038`), Joe Mixon has prop lines but is not on
the captured Bengals roster, so his lines stay unmatched and exercise the manual-match flow.

### Deterministic stage derivation

`internal/sandbox/derive.go` exposes `DeriveScoreboard(finalJSON, stage, clock)` so the registry keeps a single unedited
final ESPN capture (`scoreboard_week9_final.json`, 15 final games) as the source of truth:

- `sunday-complete` returns a byte-identical clone of `scoreboard_week9_final.json` (`Captured`).
- `morning`, `early-loss`, and `all-clear` preserve top-level provider metadata, teams, venues, broadcasts, and IDs
  while updating only event status, clock, scores, linescores, and winner flags relative to `clock` (`Derived`):
  - `morning`: sets every event to `STATUS_SCHEDULED`, zeroes scores, and clears linescores and winner flags.
  - `early-loss`: marks events within `4h` after kickoff (`kickoff <= clock` and `clock - kickoff < 4h`, i.e., the
    Madrid game) as `STATUS_IN_PROGRESS` at Q3 with live scores summed from real Q1–Q3 linescores and truncated
    linescores; older games (Thursday) remain final and later games remain scheduled.
  - `all-clear`: keeps Thursday and Sunday games (`kickoff <= clock`) at their real final state and resets the Monday
    night game (`kickoff > clock`) to `STATUS_SCHEDULED`.

### Empty fallbacks

Every other slate game answers its optional research and props requests with an empty fallback instead of failing the
sync. A fallback is a request pattern, not a capture. It applies only when no exact fixture matches, and the transport
marks its response with `X-Sandbox-Replay: empty`, so a debugging session can tell the two apart.

| Fallback | Request pattern | Body | Why |
| --- | --- | --- | --- |
| `props-empty` | `GET parlay-api.com/.../props` | `[]` | Only the five covered Week 9 games have prop boards. The empty array still carries credit headers above the props floor. |
| `summary-empty` | `GET site.api.espn.com/.../summary` | `{}` | A game outside the five covered Week 9 games has no captured injury report. |
| `roster-empty` | `GET site.api.espn.com/.../teams/*/roster` | `{"athletes":[]}` | Only the ten teams in the five covered Week 9 games have captured rosters. |
| `gamelog-empty` | `GET site.web.api.espn.com/.../athletes/*/gamelog` | `{}` | Only the sixteen athletes across the five covered prop boards have captured game logs. |

The paths use `path.Match` patterns, so `*` matches one path segment and query parameters are ignored. Each stage
registers the same four fallbacks. The game card then renders its normal "No prop lines available yet." message and the
research page shows no injuries instead of logging a replay miss. A request outside these four surfaces still fails
closed, and the sandbox tests keep the featured game's captures non-empty so a client change or fixture drift cannot
hide behind a fallback.

### Provenance

Every fixture declares `Captured` or `Derived`. Captured bytes are real provider responses trimmed only by removing
whole events or rows. Derived bytes are edited, synthesized, or deterministically transformed snapshots, and the
registry rejects a derived fixture without a note. The distinction is deliberate: the captured final scoreboard, event
list, line board, outdoor weather captures, nflverse CSVs, rosters, summaries, and player game logs exercise the real
parsers on real provider shapes, while the in-memory `DeriveScoreboard` snapshots (`morning`, `early-loss`, `all-clear`)
and the roster-grounded prop boards fill gaps without pretending a provider sent them.

### Credit headers

The seven Parlay API fixtures (events, game lines, and the five `/props` boards) carry `X-Requests-Remaining`,
`X-Requests-Used`, and `X-Requests-Last`. Remaining starts at 620 after the free event list, falls to 617 when the
3-credit line call is bought, and sits at 614 on each `/props` response. Those balances sit above
`refresh.OddsLinesFloor` (50) and `refresh.OddsPropsFloor` (150), so the normal event, line, and lazy prop paths enforce
their floors instead of silently skipping work.

## Adding a response

1. Save the real body under the matching `internal/ingest/{source}/testdata/` directory. Trim it only by removing whole
   events or rows, and update that directory's README.
2. Add a `sandbox.Fixture` to `morningFixtures` or `week9Weather` with the exact method, URL, query, stage, and
   provenance. A derived file must explain what it was built from in `Note`. Stage scoreboards are derived in
   `week9Fixtures` via `DeriveScoreboard` from `scoreboard_week9_final.json`, and `stageFixtures` reuses the morning
   supporting responses under each stage.
3. If the request is an optional surface that most games do not capture, add a `sandbox.Fallback` to `week9Fallbacks`
   instead, with a provider-shaped empty body and a note saying why the scenario leaves it empty.
4. Run `go test ./internal/sandbox`. The tests drive the real clients, so a changed query, week, team name, or kickoff
   fails visibly instead of falling through to a provider.

## Tests

`internal/sandbox/derive_test.go` verifies `DeriveScoreboard` for `sunday-complete` byte identity, `morning` /
`early-loss` / `all-clear` status transitions through `espn.Client.Scoreboard`, linescore-derived Q3 live scores,
determinism, and invalid input handling.

`internal/sandbox/sandbox_test.go` covers the replay end to end:

- the ESPN scoreboard parses all 15 Thursday, Sunday, and Monday games for week 9;
- each later stage parses its own coherent slate: 1 live game, 1 Thursday final, and 13 scheduled at `early-loss`; 14
  finals with the Monday game still scheduled at `all-clear`; and 15 finals at `sunday-complete`;
- Parlay API's event list matches all 14 Sunday/Monday games and the 3-credit line board parses every market with its
  saved credits;
- all 10 outdoor kickoffs resolve three-hour forecasts from real Open-Meteo captures (`forecast_lumen.json` and 9
  archive captures);
- nflverse replays the 2026 player crosswalk, team stats, player stats, snap counts, and expected points;
- the five covered prop boards parse through Parlay API's flat `/props` shape;
- the 10 covered teams' rosters parse, the 5 game summaries yield key-position injuries, and the 16 prop-board athletes
  have game logs with games played;
- another game's props, summary, rosters, and game logs return labeled empty bodies instead of replay misses, while an
  unknown week, an unregistered The Odds API request, an unknown stage, and a missing fixture file all fail closed.

`internal/sandbox/history_test.go` verifies `SeedHistory` across Weeks 5–8 and active Week 9: pre-kickoff `odds:lines`
and `espn:roster:{id}` archives at `MorningTime()`, replayable review checks, all four `Process vs. Outcome` quadrants,
Record Book qualification, streaks, earned tags, wagers, and active-week grading.

`internal/sandbox/state_test.go` covers the one-row stage record, rejects a stage the registry does not know, and checks
the scenario clock and every stage name and time. `internal/sandbox/review_test.go` checks the catalog declarations,
resolution errors naming the scenario with `ErrReviewTarget`, and paths built from the seed and store.
`cmd/server/sandbox_test.go` covers the info route's `scenarios` and `active` fields, every scenario resolving in every
stage, unresolved targets answering 500, and the unchanged `fixtures` field. It then boots a fresh sandbox through the
real clients and refresh, asserts the whole morning landed offline with only the seeded pre-kickoff `odds:lines` and
`espn:roster:*` archive rows (55 rows), and reconstructs the runtime to show the stage and clock survive a restart
without re-fetching. It also resets twice and compares the people, memberships, slip, legs, results, activity, games,
and sync state; proves the seeded people and slip are real service rows; checks that manual edits and a stale failure
backoff disappear; shows a sentinel normal dev file is untouched; observes the post-commit week and slip signals; and
proves the signed-in persona keeps a working session and shared group after reset.
`TestSandboxRecordBookReflectsGradedStages` verifies `/record` and `/record/members/{id}` render qualified members,
earned tags, Dollar P/L, `Sole killer`, and replayed book cut + `Process vs. Outcome` stamps after boot, stage
transitions, and reset. One server test opens the featured game the way a browser does: it syncs props, resolves Joe
Burrow against the replayed roster, reads the injury report, and fetches his game log, so a missing research fixture
fails the suite instead of only showing up in the logs. Another opens a non-featured game and checks that its props and
research land as empty rather than failing the sync.

For stages, the server tests select each target directly and in sequence, reset back to morning, and check that early
loss settles the slip `LOST` while five legs stay pending, all-clear wins every leg with every Thursday and Sunday game
final, and Sunday completion makes all 15 games final. They exercise the HTTP stage route with real cookies and render
the controls, pick board, and hub pages, reject unknown stages without changing rows, clock, or cookies, race a
page-load kick against a stage change, and prove the stage route is absent outside sandbox mode.

For the in-app drawer, `internal/web/layout_test.go` (`TestLayoutSandboxDrawerTriggerAndDialog`,
`TestLayoutMatchesAppJSSandboxDrawerIDs`) verifies that `#sandbox-drawer-trigger` and `#sandbox-drawer-dialog` render
only when `.Sandbox` is non-nil and match the element IDs wired in `web/static/app.js`. In `cmd/server/sandbox_test.go`,
`TestSandboxDrawerEndpointAndChrome` covers `GET /dev/sandbox/drawer` and `SandboxChrome` labels,
`TestSandboxInPlaceStageAndPersonaSwitching` verifies in-place stage and persona switches from authenticated screens,
and `TestNonSandboxModeOmitsSandboxMarkupAndRoutes` proves non-sandbox builds omit all sandbox markup and return `404`
for `/dev/sandbox/drawer`.
