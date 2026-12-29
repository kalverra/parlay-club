# Design: Collapsible live slips, jersey numbers, and live leg research

## Key decisions

- **Approach:** Add `jersey` to ESPN roster ingestion and `roster_players` (zero extra API calls), convert `/live` slip
  cards into native `<details>` disclosures with auto-collapsed busted/settled slips and client-side toggle persistence
  across HTMX/SSE swaps, sort `/live` by liveness with a top summary/filter strip, and add a live-safe
  `GET /research/legs/{id}/preview` endpoint guarded by `slips.LegVisible` so every live leg gets an inline
  `"Research ▾"` toggle even after kickoff. Ruled out moving busted slips to a separate tab so players can still peek at
  leg results with one tap.
- **Touches:** `internal/ingest/espn/roster.go`, `internal/db/migrations/` (next migration adding
  `roster_players.jersey`), `internal/db/players.go`, `internal/refresh/`, `internal/web/` (`live.go`, `research.go`,
  `media.go`, `engagement.go`, `engagement_test.go`), `web/templates/partials.html`, `web/static/app.js`, and docs
  (`docs/reference/schema.md`, `docs/reference/data-sources.md`, `docs/reference/routes.md`, `docs/concepts/slips.md`).
  SSE deadlines, live ticks, and Versus pre-reveal privacy boundaries stay unchanged.
- **Done when:** On `/live`, alive slips render expanded at the top (with `WON` legs softly dimmed), busted/settled
  slips render auto-collapsed at the bottom with a summary header, manual expand/collapse and `Alive only` filter
  survive live SSE refreshes, player legs show `#NN` under portraits/names, and tapping `"Research ▾"` on a live leg
  opens its cached Last-5/matchup preview against the leg's line (while returning 404 for hidden pre-reveal Versus
  legs).

## Context

`GET /live` (`internal/web/live.go`) renders `LivePage` over one continuous SSE connection (`GET /live/events`). On
`slip-updated` or `board-updated`, HTMX swaps `#live-panel` (`GET /live/panel`). Today every `LiveSlipCard` is rendered
as an always-expanded `<article>` in `web/templates/partials.html`, with no collapse control, no busted/alive filter,
and no per-leg research disclosure.

Two existing seams make this clean:

- ESPN's `/teams/{id}/roster` payload already contains `"jersey": "17"` on every athlete item;
  `internal/ingest/espn/roster.go` currently ignores it.
- `web/static/app.js` already snapshots and restores `details[data-keep-open]` across HTMX swaps on the pick board
  (`snapshotPickDetailOpenState` / `restorePickDetailOpenState`).
- `internal/web/research.go` already serves `GET /research/bet/preview`, but `research.Service.LoadBet` intentionally
  rejects kicked-off games because pre-kickoff `odds` lines are closed. Meanwhile `slips.LegVisible` in `internal/slips`
  is the required privacy guard for any `/legs/{id}` or leg-scoped route (enforced by Versus privacy tests).

### Before

```mermaid
flowchart LR
  SSE["/live/events (SSE)"] -->|"slip-updated"| PANEL["GET /live/panel"]
  PANEL --> CARDS["All LiveSlipCards expanded<br/>(no sort/filter, no jersey #, no research)"]
  ESPN["ESPN /roster JSON<br/>(has jersey, dropped)"] --> DB[("roster_players")]
```

## Approach

### After

```mermaid
flowchart LR
  ESPN["ESPN /roster JSON<br/>(parses jersey)"] --> DB[("roster_players.jersey")]
  DB --> MEDIA["web.legMedia<br/>(Headshot + Jersey)"]
  SSE["/live/events (SSE)"] -->|"slip-updated"| PANEL["GET /live/panel<br/>(sorted: alive -> upcoming -> busted/settled)"]
  PANEL --> STRIP["Summary strip + Alive-only toggle"]
  PANEL --> DETAILS["<details data-live-slip-card><br/>(alive open, busted auto-collapsed;<br/>app.js preserves user overrides)"]
  DETAILS --> LEG["Live leg row<br/>(portrait + #NN + dimmed WON + Research ▾)"]
  LEG -->|"lazy HTMX"| PREV["GET /research/legs/{id}/preview<br/>(slips.LegVisible -> live-safe player/team preview)"]
```

### 1. Jersey numbers from ESPN rosters (`internal/ingest/espn/`, `internal/db/`, `internal/refresh/`)

- Add `Jersey string` to `espn.RosterPlayer` and decode `jersey` (trimmed, max 4 chars, digits only) in
  `internal/ingest/espn/roster.go`.
- Add the next SQLite migration (`0047_roster_jersey.sql`, or next available sequence) adding
  `jersey TEXT NOT NULL DEFAULT ''` to `roster_players`.
- Update `db.RosterPlayer`, `UpsertRosterPlayers`, `RosterForTeams`, `RosterPlayerByID`, and `refresh` roster mapping to
  persist and return `Jersey`.
- Thread `PlayerJersey string` through `legMedia` (`internal/web/media.go` / slip & live leg view models) so player
  portraits on `/live`, single-slip live views, slip hubs, and player research show a compact `#17` tag directly under
  the portrait/name when non-empty.

### 2. Collapsible slips, sorting, filter strip, and WON dimming (`live.go`, `partials.html`, `app.js`)

- **Classification & sorting (`internal/web/live.go`):** Classify each `LiveSlipCard` with `State` (`alive`, `upcoming`,
  `busted`, `cashed`, `settled`) and compact `SummaryLine` (e.g., `2/4 hit · 1 busted`, `3/3 hit`). A
  Co-Op/Single-Player slip is `busted` when `Result == LOST` or `Live.State == "lost"`; a Versus slip is `busted` for
  the viewer when the viewer's own ticket is busted (`Result == LOST` or viewer has a `LOST` leg) and all games are done
  or the viewer cannot cash. Sort `LiveSlips`: alive in-progress first (highest live hit chance / closest to cashing
  first), then upcoming, then cashed/busted/settled at the bottom.
- **Collapsible `<details>` markup:** Wrap each slip card in
  `<details data-live-slip-card="{{.ID}}" data-default-open="{{if .DefaultOpen}}1{{else}}0{{end}}" {{if .DefaultOpen}}open{{end}}>`.
  - `DefaultOpen` is `true` for `alive` slips and `false` for `busted` / `settled` slips.
  - `<summary>` holds the mode banner (emblem, group pill, slip name, status pill `Live 62%` / `BUSTED` / `CASHED`,
    compact leg tally, chevron, and `Open slip` link).
  - Inside active slips, apply subtle muted opacity (`opacity-70`) to already-decided `WON` legs so pending sweating
    legs pop visually.
- **Top summary & filter strip:** Render `N alive · M busted · K cashed` above the slip list with a client-side
  `Alive only` toggle button (`data-live-filter-alive`, `data-track="live-filter-alive"`).
- **State preservation in `app.js`:** Track per-slip manual overrides in a `Map<slipID, boolean>` (recording only when
  the user clicks a slip's `<summary>`) and the `Alive only` toggle state in memory/sessionStorage. On `htmx:afterSwap`
  of `#live-panel`, re-apply user overrides (while letting newly busted slips that the user never manually opened
  auto-collapse naturally) and re-apply the `Alive only` filter. Also keep any open per-leg `"Research ▾"` `<details>`
  state intact across swaps when the leg is still rendered.

### 3. Live-safe per-leg research preview (`internal/web/research.go`, `internal/research/`)

- Add `GET /research/legs/{id}/preview` (registered in `nonScreenRoutes` in `internal/web/engagement_test.go`, and
  covered by the Versus route-walk privacy test).
- Handler checks group membership and `slips.LegVisible(ctx, store, legID, user.ID, now)` — returning `404` for missing
  or hidden pre-reveal Versus legs (matching `/legs/{id}` privacy contract).
- For visible legs:
  - **Player prop legs** (with `PlayerID` or resolvable player): call `research.Service.LoadPlayer` with
    `LegMarket: leg.MarketType` and `LegLine: leg.Line`, which reads cached `player_gamelogs` and
    `nflverse_player_weeks` and works identically before, during, and after kickoff with zero external API calls. Render
    a compact phone-first preview partial (Last-5 bar chart against the leg's saved line, L5 hit rate, matchup/opp
    defense rank, and link to full player research).
  - **Game/team market legs** (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`): load cached team EPA ranks, weather, and injuries
    from `games` + `nflverse_team_weeks` (no pre-kickoff odds required) and render a compact team matchup preview.
  - **`OTHER` / unlinked legs:** omit the `"Research ▾"` toggle.
- On `/live` and single-slip Live view, render `<details class="mt-1.5" data-live-leg-research="{{.ID}}">` with
  `<summary data-track="live-leg-research">Research ▾</summary>` that lazy-loads `GET /research/legs/{{.ID}}/preview` on
  first toggle (`hx-trigger="toggle once"`).

## Verification

- Standard unit, lint, and template checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`
- `internal/ingest/espn` and `internal/db` tests verifying `jersey` parsing from roster JSON fixtures, migration schema,
  and `UpsertRosterPlayers` / `RosterForTeams` round-trip.
- `internal/web` tests for `/live` verifying:
  - Alive slips default `open`, busted/settled slips default collapsed (no `open` attribute), and sort order places
    alive before busted.
  - Summary strip counts (`alive`, `busted`, `cashed`) and `Alive only` toggle markup render accurately.
  - Player legs render `#NN` jersey numbers and `WON` legs carry the dimmed class.
  - `GET /research/legs/{id}/preview` returns 200 with cached player/team preview **after kickoff**, returns 404 for
    another group's leg, and returns 404 for an opponent's hidden pre-reveal Versus leg (including passing the Versus
    route-walk test).
- Engagement tests (`TestEngagementTemplates`, `TestEngagementRoutes`) pass with the new `data-track` names and
  `nonScreenRoutes` entry.

## Risks

- **Versus privacy leak on the new leg preview route:** Mitigated by enforcing `slips.LegVisible` before any player/game
  lookup and returning plain 404 on hidden legs, verified by the existing Versus route-walk test.
- **SSE swaps snapping open/closed state back on `/live`:** Every 25-second live tick can trigger `#live-panel` swap.
  Mitigated by tracking explicit user toggle overrides in `app.js` and re-applying them in `htmx:afterSwap` before
  paint.
- **Existing DB rows have empty `jersey` until next roster sync:** UI omits the `#NN` badge cleanly when
  `PlayerJersey == ""`, and the next normal roster refresh populates it with zero extra API calls.

## TODO

### Phase 1: Parse and store ESPN player jersey numbers

Complexity: low (follows existing `headshot_url` / `injury_status` pattern across `espn`, `db`, `refresh`, and
`web.legMedia`)

Risk: low (additive nullable/defaulted column in a new migration with full unit-test coverage and graceful empty
fallback)

- [x] Decode `jersey` in `internal/ingest/espn/roster.go`, add migration `0047_roster_jersey.sql` (next sequence) for
      `roster_players.jersey`, update `internal/db/players.go` and `internal/refresh/` roster sync to persist it, and
      add ingest/store tests; update `docs/reference/schema.md` and `docs/reference/data-sources.md`.
- [x] Expose `PlayerJersey` in `internal/web` leg media and render `#NN` beneath player portraits/names on `/live`, slip
      hubs, and player research (`web/templates/partials.html`), with template tests verifying display when present and
      clean omission when empty.

### Phase 2: Collapsible live slips, sorting, filter strip, and WON-leg dimming

Complexity: medium (coordinates slip liveness classification/sorting in `internal/web/live.go`, `<details>` card layout
in `partials.html`, and HTMX/SSE override preservation in `web/static/app.js`)

Risk: medium (live page refreshes continuously over SSE; regressions in DOM preservation or Versus card rendering would
disrupt live Sunday tracking)

- [x] Update `internal/web/live.go` and `web/templates/partials.html` to sort live slips (alive first, busted/settled
      last), wrap each slip in a collapsible `<details>` with summary header (auto-collapsing busted/settled slips), add
      the top alive/busted summary strip + `Alive only` toggle, dim `WON` legs inside active slips, and register new
      `data-track` names in `internal/web/engagement.go`, with handler tests in `internal/web/live_test.go`.
- [x] Update `web/static/app.js` to preserve manual slip expand/collapse overrides, `Alive only` filter state, and open
      leg research panels across `#live-panel` HTMX swaps, with static/JS behavior tests.

### Phase 3: Live-safe per-leg research toggle on `/live`

Complexity: medium (adds a post-kickoff research preview path spanning `internal/web/research.go`, `internal/slips`
visibility guards, and live leg templates)

Risk: medium (touches Versus leg visibility boundaries and route allowlists; must stay strictly read-only on cached
SQLite data)

- [x] Add `GET /research/legs/{id}/preview` in `internal/web/research.go` (guarded by group membership and
      `slips.LegVisible`, registered in `nonScreenRoutes` in `internal/web/engagement_test.go`) rendering a compact
      live-safe player or team preview partial, wire the lazy `"Research ▾"` `<details>` toggle onto live leg rows in
      `web/templates/partials.html`, add handler and Versus privacy tests, and update `docs/reference/routes.md` and
      `docs/concepts/slips.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
