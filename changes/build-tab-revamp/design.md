# Design: Revamp Research into the Build Slip Builder

## Key decisions

- **Approach:** Replace the search-first Research landing page with a persistent **Slip Builder** shell under the
  **Build** nav tab (`Wide: true` on desktop, sticky bottom dock on phones) that binds to an active open slip or lazily
  creates/reuses a solo **Draft slip**. Inside the shell, an HTMX view switcher toggles between **Best Fits** (default,
  cross-game first, strict `+EV` + low-vig/stat proof cards + Auto-Finish strip), **Game Scripts** (one top single leg
  per game environment, with optional SGP stacks collapsed behind an SGP-tax disclaimer), and **Explore** (existing
  search/filter browser upgraded with live slip-impact badges). Every non-obvious betting or stat term renders as a
  clickable inline layman's pop-up backed by the existing Docs glossary registry.
- **Touches:** `internal/analyzer` (strict `+EV` struct on `LegReport`), `internal/research` (Best Fits visual signal
  assembly and deterministic Game Scripts classifier), `internal/web` (Build nav label, `/build` route alias +
  `/research` handler revamp, target-slip/Draft workbench, HTMX partials, `glossaryEntries` + `term-tip` helper,
  engagement allowlist), `web/templates` (Build shell, dock/workbench, visual proof cards, Game Scripts, Explore,
  `term-tip`), `GLOSSARY.md`, `AGENTS.md`, and `docs/`. Must not change: `Price tag` or `Parlay grade` scoring formulas,
  Versus privacy boundaries (`slips.LoadView` / `slips.LoadPicks` only), paid odds API call budgets (zero new external
  calls), or Tier 2 `/research/bet` and `/research/players/{id}` deep-dive routes.
- **Done when:** Opening the **Build** tab with no open slip immediately lets a member add legs into a seamless Draft
  slip (or switch to an open club slip), see live Parlay grade/pacing/conflicts update in the dock or desktop workbench,
  switch cleanly between **Best Fits**, **Game Scripts** (cross-game first with SGP-tax disclaimer on stacks), and
  **Explore**, see strict `+EV` badges only when offered odds beat a real market `FairRef`, and tap any betting/stat
  term (`+EV`, `Vig`, `Fair Odds`, `SGP Tax`, `xYds`, `EPA`, `WOPR`, `CPOE`) to read a layman's pop-up.

## Context

Today `internal/web/research.go` serves `GET /research` and `GET /research/explore` as a single-column search and filter
form (`ResearchExploreView`) backed by `board.Loader` and `research.Service`. Adding a bet opens a separate modal
(`GET /bets/add-sheet`) that posts to a slip without showing the slip's live grade, pacing, or conflicts in context.

Key existing seams and invariants this design builds on:

- **Zero-credit cached reads:** `research.Service` and `board.Loader` read SQLite only (`odds`, `games`,
  `roster_players`, `player_gamelogs`, `nflverse_player_weeks`, `nflverse_team_weeks`). Paid syncs stay gated to
  explicit user actions (such as "Load props" on a game with no cached props).
- **Market fair reference:** `analyzer.ResolveFairRef(leg, game)` already resolves de-vigged fair probability in
  priority order (`FairSourceSharp` -> `FairSourceConsensus` -> `FairSourceTwoWay` -> `FairSourceOneWayEst` ->
  `FairSourceNone`).
- **Parlay highlights & optimizer:** `board.SelectHighlights` and `board.OptimizeParlays` already accept
  `SlipLegs []analyzer.Leg`, `RiskMode`, and `TargetLegs`, and default to cross-game builds (`maxPerGame = 1` on
  multi-game slates) while filtering out Red construction conflicts.
- **Draft slips & Versus privacy:** `db.Store.FindOrCreateDraftSlip` creates or reuses a solo `DRAFT` slip for a week.
  `internal/web` and `internal/research` may never read raw opponent legs; every viewer-facing slip read must go through
  `slips.LoadView` / `slips.LoadPicks` (enforced by `versus_call_guard_test.go` and `versus_route_walk_test.go`).
- **Engagement & layout invariants:** Every full-page signed-in GET route must be registered in
  `internal/web/engagement.go`, every button/control must carry a `data-track` name in `engagementTapNames`, HTML
  responses for `/research` stay under the 150 KB test cap, and `Page.Wide = true` already enables the two-column
  desktop layout in `web/templates/layout.html`.
- **Docs glossary:** `internal/web/docs.go` owns the static `glossaryEntries` slice rendered at
  `/docs/glossary#term-<slug>`.

### Before

```mermaid
flowchart LR
  NAV["Bottom nav: Research (/research)"] --> EXP["researchExplore<br/>(search + dropdowns + chips)"]
  EXP --> BOARD["board.Loader"]
  EXP --> FLAT["Flat ResearchCardView list"]
  FLAT --> MODAL["GET /bets/add-sheet modal"]
  MODAL --> SLIP["POST /slips/{id}/legs"]
```

## Approach

### After

```mermaid
flowchart LR
  NAV["Bottom nav: Build (/build -> /research)"] --> SHELL["Build shell (Wide: true)<br/>Target slip or auto Draft"]
  SHELL --> DOCK["Live Slip Dock (phone)<br/>Workbench (desktop)"]
  SHELL --> SWITCH["HTMX view switcher<br/>view=fits | scripts | explore"]
  SWITCH --> FITS["Best Fits<br/>(strict +EV, low-vig/stats,<br/>OptimizeParlays auto-finish)"]
  SWITCH --> SCRIPTS["Game Scripts<br/>(1 top leg/game,<br/>collapsed SGP w/ tax note)"]
  SWITCH --> EXPLORE["Explore<br/>(search + filters + slip impact)"]
  FITS --> IMPACT["Slip Impact preview<br/>(ReviewSlip delta)"]
  SCRIPTS --> IMPACT
  EXPLORE --> IMPACT
  FITS --> TIP["term-tip pop-ups<br/>(glossaryEntries)"]
  SCRIPTS --> TIP
  IMPACT -->|"1-tap HTMX add/remove"| DOCK
```

### 1. Strict `+EV` in `internal/analyzer`

Add a small, pure `ExpectedValue` struct to `analyzer.LegReport` (without changing `ValueGrade` / `PriceTag` or
`ParlayGrade` scoring):

```go
type ExpectedValue struct {
    Valid     bool       // true when a market-derived FairRef exists (sharp, consensus, or two_way)
    Positive  bool       // true strictly when Valid && EVPct >= 0.5
    EVPct     float64    // (FairProb * DecimalOdds - 1) * 100
    FairOdds  int        // FairProb converted to American odds for display
    FairLabel string     // e.g. "Pinnacle", "DK + FD no-vig"
    Source    FairSource
}
```

- `ComputeEV(leg Leg, fair FairRef) ExpectedValue` runs inside `GradeLeg` using the `FairRef` already resolved there.
- **Strict, narrow rule:** `Valid` is true only when `leg.Odds != 0` and `fair.Source` is one of `FairSourceSharp`,
  `FairSourceConsensus`, or `FairSourceTwoWay`. `FairSourceOneWayEst` (estimated ATD hold) and `FairSourceNone` never
  produce a `+EV` badge.
- `Positive` requires `EVPct >= 0.5` so rounding noise never flashes a bogus `+0.1% EV` badge. When `Positive` is false,
  cards never claim `+EV`; they surface **Low Vig** / **Good Price** + statistical backing instead.

### 2. Glossary amendment and inline `term-tip` pop-ups

- Amend `GLOSSARY.md`: update `Price tag`'s `_Avoid:_` line so `+EV` and `edge` are no longer banned project-wide, and
  add concise definitions for **Positive expected value (+EV)**, **Vig (hold)**, **Fair odds**, and **SGP tax**. Update
  the tone rule in `AGENTS.md` and `docs/concepts/analyzer.md` to allow clear, honest `+EV` terminology paired with
  layman's explainers.
- Add matching entries in `internal/web/docs.go` `glossaryEntries` for `ev`, `vig`, `fair-odds`, `implied-prob`,
  `key-number`, `sgp-tax`, `xyds`, `epa`, `wopr`, and `cpoe`.
- Add a template function `termTip(slug, label, from)` and partial `term-tip` in `web/templates/partials.html` that
  looks up `GlossaryEntry` by slug and renders a dotted-underline `<details>` (or native `popover`) tap target with a
  1–2 sentence layman's blurb, example, and `Full glossary →` link to `/docs/glossary?from=<from>#term-<slug>`. Keeping
  `glossaryEntries` as the single source of truth guarantees zero drift between pop-ups and `/docs/glossary`.

### 3. Build tab shell, target slip resolution, and live workbench

- **Navigation & routing:** Rename the bottom-bar tab label from `Research` to `Build` (`Href: "/research"` or
  `"/build"` with `GET /build` serving the same handler / redirecting cleanly and registered in `engagement.go` so
  existing `/research` bookmarks and deep links continue working).
- **Seamless target slip resolution:** `resolveBuildTargetSlip(ctx, user, groupID, weekID, requestedSlipID)`:
  1. If `slip_id` is provided, load it through `slips.LoadView` (enforcing group membership and Versus privacy) and
     verify it is editable (`OPEN` or the viewer's `DRAFT`).
  2. Otherwise, pick the viewer's most recently active editable open slip in the current group/week if one exists.
  3. If no open slip exists (or when the user chooses **New Draft** in the slip picker), call
     `store.FindOrCreateDraftSlip(ctx, soloGroupID, weekID, user.ID)` so the user can add legs immediately without
     leaving the screen.
- **HTMX workbench sync:** Adding a leg (`POST /research/build/add` or existing `POST /slips/{id}/legs` with a `build=1`
  context) or removing a leg returns an updated `#build-workbench` (OOB) and refreshes the active view's slip-impact
  badges in one round trip. On phones (<1024 px), `#build-workbench` renders as a compact sticky bottom dock
  (`2 legs · Grade B · +260 · View ▲`) that toggles a slide-up sheet; on desktop (`lg:`), `Page.Wide = true` places it
  in a persistent right-hand column.

```mermaid
sequenceDiagram
  participant U as Browser (Build tab)
  participant W as internal/web (researchHandlers)
  participant S as slips.LoadView / Draft
  participant R as internal/research + board
  participant A as internal/analyzer

  U->>W: GET /research?view=fits&slip_id=...
  W->>S: resolve target slip (or FindOrCreateDraftSlip)
  W->>R: load cached week board + nflverse + game logs
  R->>A: GradeLeg (with EV) + ReviewSlip baseline & per-card delta
  W-->>U: Build shell + active view + #build-workbench
  U->>W: POST /slips/{id}/legs (HTMX from card or Auto-Finish)
  W->>S: add leg(s) via slips.Service
  W-->>U: OOB #build-workbench + refreshed view cards
```

### 4. Dynamic View Switcher (`Best Fits` | `Game Scripts` | `Explore`)

`GET /research/explore` (and `GET /research`) accepts `view=fits|scripts|explore` (default `fits`, persisted in URL
query params via `HX-Push-Url`).

- **View 1: `Best Fits` (`internal/research/builder.go`):**
  - **Auto-Finish strip:** Calls `board.OptimizeParlays` with the target slip's legs, `RiskMode`
    (`safe|balanced|longshot`), and `TargetLegs` (`2..6`), defaulting to cross-game builds (`MaxPerGame: 0` -> 1 per
    game on multi-game slates). Renders a one-tap **Add all** form alongside a preview of the resulting `ParlayGrade`
    and combined odds.
  - **Visual Proof Cards:** Prefilters the cached week board (dropping already-picked legs and Red conflicts with the
    active slip), scores candidates so cross-game plays lead, strict `+EV` plays rank first when present, and low-vig +
    stat-backed plays follow. Each card carries compact, server-rendered SVG/CSS visual data:
    - **Price Spectrum Bar:** offered book price vs. market median vs. fair odds + hold % + `+EV` badge (only when
      `EV.Positive`).
    - **Stat Proof Strip:** L5 mini-bars + median vs. line (`player_gamelogs`), `FFOpportunity` actual-vs-expected delta
      (`xYds` / `xRec`), opponent EPA rank bar (`nflverse_team_weeks`), or vacated-usage note when a same-position
      teammate is `Out`.
    - **Slip Impact Line:** Lightweight `ReviewSlip` delta (`Grade B → A`, `Cross-game fit`, `Adds Late window`, or
      `SGP tax` / `Red conflict` warning when same-game).
  - Filter chips inside `Best Fits`: `All`, `+EV Only` (with count), `Stats Edge`, `Game Lines`, `Props`.

- **View 2: `Game Scripts` (`internal/research/scripts.go`):**
  - Pure deterministic classifier `ClassifyGameScripts(games, rows, signals, slipLegs)` assigns each upcoming game a
    primary script badge from cached signals:
    - **Shootout:** high game total (`>= 48.5`) or top-10 passing EPA offense vs. bottom-12 pass defense outdoors in
      calm weather / indoors.
    - **Wind Under:** outdoor game with severe wind/gusts (`>= 18 mph` sustained or `>= 25 mph` gusts) or heavy precip.
    - **Clock Drain:** heavy favorite (`spread <= -6.5`) with positive rush EPA advantage.
    - **Vacated Usage:** key `WR`/`RB`/`TE` listed `Out` or `IR` with notable prior target/carry share.
    - **Matchup Spot:** fallback for remaining games with notable EPA or price edges.
  - **Anti-SGP-tax default:** Each game card promotes **one Top Single Leg** that fits the script and adds no Red
    conflict to the active slip, encouraging members to pick 1 leg per game across multiple scripts.
  - **Optional SGP stack:** If a Green-lint correlated pair exists in that game, it renders inside a collapsed
    `<details>` (`Same-game stack — SGP tax applies`) with an explicit layman's disclaimer and `term-tip` for `sgp-tax`.

- **View 3: `Explore`:**
  - Keeps the existing search combobox, Game/Player dropdowns, Bet type / Grade / Sort chips, and "Load props" button
    inside the Build shell, upgrading each card with the same **Slip Impact Line** and direct one-tap **+ Add** into the
    active target slip (keeping `/bets/add-sheet` available as fallback).

### Trade-offs & rejected options

- **Client-side JS framework for the workbench:** Rejected. HTMX OOB swaps + server-rendered HTML/CSS/SVG keep the PWA
  fast on phones, match the rest of the codebase, and avoid duplicating analyzer logic in JS.
- **Showing `+EV` on one-way estimated ATD lines:** Rejected. `FairSourceOneWayEst` assumes a static 12% hold; showing
  `+EV` on an estimate would mislead users and erode trust in the badge.
- **Promoting SGP stacks at the top of Game Scripts:** Rejected. Books tax correlated SGP payouts; leading with one
  clean cross-game leg per script aligns narrative handicapping with better parlay math.

## Verification

- **Unit & package tests:** `go test -short ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.
- **Strict `+EV` tests (`internal/analyzer`):** Verify `ComputeEV` returns `Positive: true` only when `FairRef.Source`
  is `sharp`, `consensus`, or `two_way` and `EVPct >= 0.5`; verify `one_way_est`, `none`, and negative/zero EV return
  `Positive: false`; verify `PriceTag` and `ParlayGrade` scores are unchanged.
- **Game Scripts & Best Fits tests (`internal/research`):** Deterministic fixture tests for `Shootout`, `Wind Under`,
  `Clock Drain`, `Vacated Usage`, and fallback scripts; verify each script selects one cross-game top leg first and
  gates SGP stacks behind the SGP-tax disclaimer; verify `Best Fits` ranks `+EV` first when present and degrades cleanly
  to low-vig + stats when no `+EV` exists or when `nflverse` rows are missing.
- **Handler, Draft, & Versus privacy tests (`internal/web`):**
  - Opening `/research` (and `/build`) with no open slip seamlessly binds to a Draft slip and adds legs in one tap.
  - Switching `view=fits|scripts|explore` swaps cleanly via HTMX and preserves `slip_id`.
  - `TestVersusCallGuard`, `TestVersusRouteWalk`, and `TestEngagementTrackNames` pass (no raw opponent leg leaks, every
    new route and `data-track` button registered).
  - `/research` HTML payload stays under the 150 KB cap.
- **Manual / phone-first check:** Verify 375 px phone layout (sticky bottom dock, expandable tray, `term-tip` pop-ups on
  mobile Safari without double-firing) and wide desktop two-column workbench.

## Risks

- **HTML payload bloat on large slates:** Rendering visual proof bars and `term-tip` pop-ups on dozens of cards could
  push `/research` past 150 KB. Mitigation: cap initial `Best Fits` cards (e.g. 15 with "Show more"), keep SVG/CSS bars
  compact, and enforce the existing 150 KB handler test.
- **Latency of per-card Slip Impact previews:** Running `ReviewSlip` across hundreds of candidates per request could
  slow page loads. Mitigation: prefilter to the top 24–30 candidates before computing `ReviewSlip` deltas (matching
  `SelectHighlights`'s existing 24-candidate pool and 100 ms budget test).
- **Versus privacy regressions:** Binding a target slip on `/research` must never leak an opponent's unrevealed Versus
  legs into the workbench or slip-impact calculations. Mitigation: route all target-slip reads through `slips.LoadView`
  and verify with `versus_call_guard_test.go` and `versus_route_walk_test.go`.
- **Sparse data degradation:** Early in the week (before props load or when `nflverse` is stale), visual sections must
  degrade gracefully to game lines + available signals with a clear "Load props" prompt rather than empty/broken bars.

## TODO

### Phase 1: Strict +EV math, glossary amendment, and inline term explainers

Complexity: low (pure Go EV helper on existing FairRef plus static glossary entries and a small template partial)

Risk: low (isolated math and static copy fully covered by unit tests and docs lint)

- [x] Add `ExpectedValue` and `ComputeEV` to `internal/analyzer` (strictly positive only for `sharp`, `consensus`, and
      `two_way` `FairRef` at `EVPct >= 0.5`, leaving `PriceTag` and `ParlayGrade` unchanged) and wire it onto
      `LegReport` with unit tests.
- [x] Amend `GLOSSARY.md` (lift `_Avoid:_ +EV, edge` under **Price tag** and add **Positive expected value (+EV)**,
      **Vig (hold)**, **Fair odds**, and **SGP tax**), update the tone note in `AGENTS.md` and
      `docs/concepts/analyzer.md`, and add matching layman's entries to `glossaryEntries` in `internal/web/docs.go`.
- [x] Add the reusable `term-tip` template helper and partial (reading directly from `glossaryEntries` with a link to
  `/docs/glossary#term-<slug>`) and verify rendering and anchor integrity in `internal/web` tests.

### Phase 2: Build tab shell, Draft-first slip workbench, and Explore view

Complexity: medium (coordinates nav tab rename, Draft/open slip target resolution via slips.LoadView, Wide desktop
workbench + mobile dock, HTMX OOB sync, and engagement/Versus guards)

Risk: medium (modifies the primary discovery route, navigation label, and inline slip mutations; covered by handler,
Versus, and engagement tests plus phone/desktop layout checks)

- [x] Rename the Research bottom-nav tab to **Build** (page title **Slip Builder**, keeping `/research` working and
      adding `/build` route support), register routes and new `data-track` names in `internal/web/engagement.go`, and
      enable `Page.Wide = true` for the two-column desktop layout.
- [x] Implement target-slip resolution in `internal/web/research.go` (selected `?slip_id=` via `slips.LoadView`, active
      open slip, or seamless `FindOrCreateDraftSlip` fallback) and render the persistent `#build-workbench` (sticky
      bottom dock + slide-up sheet on phones, right-hand column on desktop) with live Parlay grade, Hit-chance
      staircase, pacing, linter, and one-tap leg add/remove via HTMX OOB swaps.
- [x] Mount the dynamic view switcher (`Best Fits | Game Scripts | Explore`) inside the Build shell and upgrade the
  existing **Explore** view cards with live Slip Impact lines and direct one-tap add to the active target slip, with
  full handler, Draft, and Versus privacy tests.

### Phase 3: Best Fits view with visual proof cards and Auto-Finish strip

Complexity: medium (joins board.Loader, analyzer EV/ReviewSlip deltas, research nflverse/gamelog signals, and
OptimizeParlays within the 150 KB and latency budgets)

Risk: medium (visual cards and per-card slip-impact scoring must stay fast and degrade cleanly when sharp quotes or
nflverse data are missing)

- [x] Build the `Best Fits` assembler in `internal/research` that ranks cached candidates against the active slip
      (cross-game first, strict `+EV` first when present, honest low-vig + statistical backing otherwise) and computes
      compact visual proof data (price spectrum, L5 bars vs. line, `FFOpportunity` expected-vs-actual, opponent EPA
      rank, vacated usage, and prefiltered `ReviewSlip` impact delta) with unit and latency tests.
- [x] Render the `Best Fits` view in `web/templates` with the **Auto-Finish Slip** strip (`Safe | Balanced | Longshot`,
  `2–6` legs via `board.OptimizeParlays`, one-tap batch add), `+EV Only` / `Stats` / market filter chips, compact
  CSS/SVG visual proof cards, and inline `term-tip` pop-ups, keeping `/research` under the 150 KB HTML cap.

### Phase 4: Game Scripts view and living docs

Complexity: medium (deterministic game-script classification over cached EPA, weather, injury, and odds signals plus
cross-game leg and collapsed SGP selection)

Risk: low (read-only view inside the existing Build shell with deterministic unit/handler tests and no schema or API
budget changes)

- [x] Implement `ClassifyGameScripts` in `internal/research` (`Shootout`, `Wind Under`, `Clock Drain`, `Vacated Usage`,
  `Matchup Spot`) selecting one conflict-free top single leg per game and an optional Green-stack pair when present,
  with deterministic unit tests across weather, injury, and missing-data cases.
- [x] Render the **Game Scripts** view inside the Build switcher (game environment cards, prominent cross-game Top
  Single Leg with one-tap add, and collapsed `Same-game stack — SGP tax applies` disclosure with disclaimer and
  `term-tip` pop-up) with handler tests.
- [x] Update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to document the Build
  tab, dynamic views, Draft-first workbench, and inline term explainers.

## Reviews

- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Phase 3 review: agy@gemini-4-neon-medium
- [x] Final review: agy@gemini-4-neon-medium
