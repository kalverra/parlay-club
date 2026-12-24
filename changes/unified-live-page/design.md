# Design: Unified Live page across all groups and slips

## Key decisions

- **Approach:** Add a cross-group store query (`ActiveSlipsForUser`), a multi-topic SSE handler (`Stream.ServeMany` with
  continuous live streaming and live-to-idle wind-down), and a new `/live` destination (`GET /live`, `GET /live/panel`,
  `GET /live/events`) that reuses existing live progress, Hit chance chart, parlay-aware play timeline, and Versus
  leaderboard builders.
- **Parts touched:** `internal/db` (cross-group active-slip query), `internal/live` (`ServeMany` multi-topic fan-in and
  continuous live window with idle wind-down), `internal/web` (`TabLive`, `liveHandlers`, slip-scoped `live-game-header`
  keys), `web/templates` (`live.html` and `partials.html`), and `docs/` (`live-updates.md`, `groups.md`, `slips.md`,
  `routes.md`).
- **Stream lifecycle on `/live`:** Keep the SSE stream connected continuously with 25-second free ESPN live ticks while
  any tracked week is live and the tab is visible (no 15-minute live `bye` cutoff); when all tracked weeks leave their
  live window, emit `live-state` (`live: false`) and transition to the standard 3-minute idle deadline / 15-minute hard
  cap so idle tabs still wind down.
- **Versus card scope & privacy:** Show the House-anchored live leaderboard plus only the viewer's own live game cards
  (or leaderboard-only when DNS) on revealed Versus slips; never query or render opponent picks before
  `slips.IsVersusRevealed` is true.
- **Done when:** A signed-in user can open **Live** from the bottom bar and watch every live Co-Op, Single-Player, and
  Versus slip across all their groups update continuously over one SSE stream without refreshing, with strict
  group-membership and Versus pre-reveal isolation, zero paid odds API calls, and clean idle/tab-hide/shutdown teardown.

## Context

Every slip surface today is scoped to one active group chosen by `groups.Scope` (the `pc_group` cookie). The bottom
navigation bar in `internal/web/page.go` currently renders five tabs (`Groups`, `This week`, `Pick-Em`, `Research`,
`Record Book`), and live tracking exists only on an individual slip hub (`GET /slips/{id}`) backed by a single-slip SSE
stream (`GET /slips/{id}/events`).

Existing seams we can reuse directly:

- **Group membership & active-group switch:** `loadSlip` on `GET /slips/{id}` already accepts any slip in a group the
  user belongs to and updates the `pc_group` cookie cleanly when a user taps into a slip from another club.
- **Deepened live progress & charts:** `internal/progress` already provides `EvaluateSlipFromGames`,
  `BuildSlipChartsFromSnapshots`, and `GroupLiveGames` (including parlay-aware play timeline dots, play impact, and
  per-leg sparklines). `internal/web/slips.go` exposes `slipLiveMode`, `buildLiveGames`, and `liveUpdatedStamp`.
- **Versus rules & privacy:** `internal/slips/versus.go` already provides `IsVersusRevealed`, `RevealTime`,
  `VisibleLegsForViewer`, `IsVersusEntryValid`, `RankVersus`, and `VersusRuleSummary`. `internal/web/modes.go` builds
  the House-anchored leaderboard via `buildVersusBoard`.
- **Week-wide free live sync & background refresh:** `internal/refresh/live.go` supports `KickLive(0, weekID)` to sync
  ESPN scoreboards, live box scores, and auto-grading for a whole week with zero paid API calls. `kickOnPage` in
  `cmd/server/main.go` already wraps the authenticated web mux, so `GET /live` gets on-demand background refresh
  automatically while `GET /live/panel` and `GET /live/events` are skipped.
- **Hub & client SSE (`web/static/app.js`):** `internal/live/hub.go` fans out `slip:{id}` and `week:{weekID}` signals.
  `app.js` already connects to `[data-live-url]`, handles `live-state`, `slip-updated`, `board-updated`, and `bye`,
  drops its client idle timer whenever `live-state` reports `live: true`, arms a 6-hour kickoff auto-wake timer from
  `data-next-kickoff` when `live: false`, closes on tab hide, and tracks Hit chance chart leg overlays per slip ID in
  `activeSlipChartOverlays` (`data-slip-chart`).

Constraints to preserve:

- **Single Cloud Run instance:** `/live` must open **one** `EventSource`, never one per slip card. It stays connected
  continuously while games are live on a visible tab, and must wind down cleanly when live games finish, when no games
  are live (3-minute idle / 15-minute hard cap), when the tab hides, or when `Stream.Shutdown` runs.
- **Strict authorization & privacy:** Cross-group queries must join `group_members` on `user_id = ?`, and pre-reveal
  Versus slips must never return or render opponent legs.
- **Zero paid API calls:** `/live` and `/live/events` only trigger free ESPN live sync (`KickLive(0, weekID)`) and never
  enable `PreGameOdds`.

## Approach

### 1. Cross-group active slip query (`internal/db/slips.go`)

Add a focused store query returning all active or live-eligible slips across every group the signed-in user belongs to,
including each slip's group name and group member count (so `Single-Player` vs `Co-Op` vs `Versus` framing resolves
without per-group follow-up queries):

```go
type UserSlipRow struct {
	Slip             Slip
	GroupName        string
	GroupMemberCount int
}

func (s *Store) ActiveSlipsForUser(ctx context.Context, userID int64) ([]UserSlipRow, error)
```

The query joins `slips s` -> `group_members gm ON gm.group_id = s.group_id AND gm.user_id = ?` ->
`groups g ON g.id = s.group_id` -> `weeks w ON w.id = s.week_id`, returning slips where `s.status IN ('OPEN', 'LOCKED')`
OR (`s.status = 'GRADED'` with at least one leg whose game is still `LIVE` or `SCHEDULED`, matching `slipLiveMode`'s
early-bust rule). Results are ordered by `w.season DESC, w.week_number DESC, s.created_at DESC` and hydrated with
`hydrateSlipsGameIDs`.

From the returned rows, batch-load legs (`LegsForSlips`), members (`SlipMembers`), snapshots (batched snapshot read),
and week games (`GamesForWeek` once per distinct `WeekID`) to avoid N+1 queries across groups.

### 2. Multi-topic SSE stream with continuous live mode (`internal/live/stream.go`)

Add `ServeManyOptions` and `ServeMany` on `live.Stream` alongside `ServeSlipWithOptions`, sharing the framing, ping, and
shutdown helpers:

```go
type ServeManyOptions struct {
	// ContinuousLive keeps the stream open without a 15-minute live cutoff while
	// any tracked week is in its live window, winding down to idle deadlines once
	// all tracked weeks leave their live window.
	ContinuousLive bool
}

func (s *Stream) ServeMany(
	w http.ResponseWriter,
	r *http.Request,
	slipIDs []int64,
	weekIDs []int64,
	opts ServeManyOptions,
)
```

```mermaid
stateDiagram-v2
  [*] --> Empty: no slips or weeks
  Empty --> [*]: live-state(false) + bye
  [*] --> LiveContinuous: ContinuousLive && any week live
  [*] --> IdleBounded: no week live
  LiveContinuous --> LiveContinuous: 25s tick (KickLive per live week) / events / ping
  LiveContinuous --> IdleBounded: all weeks leave live window -> live-state(false)
  IdleBounded --> IdleBounded: event resets 3m idle timer
  IdleBounded --> [*]: 3m idle or 15m hard cap -> bye
  LiveContinuous --> [*]: client disconnect or Shutdown (no bye)
  IdleBounded --> [*]: client disconnect or Shutdown (no bye)
```

```mermaid
flowchart LR
  Page["/live page<br/>data-live-url='/live/events'"] -->|"1 EventSource"| Handler["GET /live/events"]
  Handler -->|"ActiveSlipsForUser"| IDs["Deduplicated slipIDs + weekIDs"]
  IDs --> ServeMany["live.Stream.ServeMany"]
  ServeMany -->|"Subscribe slip:{id}"| Hub["live.Hub"]
  ServeMany -->|"Subscribe week:{weekID}"| Hub
  ServeMany -->|"live: connect + every 25s"| Tick["liveTick(0, weekID)<br/>per live weekID"]
  ServeMany -->|"all weeks done -> idle"| WindDown["live-state(false) + 3m/15m -> bye"]
  Hub -->|"slip-updated / board-updated"| Page
```

How `ServeMany` works:

- Deduplicates `slipIDs` and `weekIDs`. When both are empty, sends `event: live-state` (`live: false`) followed by
  `event: bye` and returns immediately so an empty Live page never holds a stream open.
- Subscribes to every `slip:{id}` and `week:{weekID}` topic on `s.hub`, forwarding signals into two buffered-1 channels
  (`slipUpdates`, `weekUpdates`) via goroutines guarded by a `stop` channel closed in `defer` before unsubscribing.
- Checks `live := anyWeekLive(weekIDs)` using `s.isLive`.
- **When `live && opts.ContinuousLive`:**
  - Sends `event: live-state` with `{"live":true,"deadlineSec":0}` and does **not** arm the 15-minute `liveDeadline`
    timer. (`app.js` already clears its client idle timer whenever `state.live === true`.)
  - Runs `s.liveTick(0, weekID)` on connect and every `s.liveTickEvery` (25s) for each `weekID` where `s.isLive(weekID)`
    is true (deduplicated per week so multiple slips in the same week share one ESPN refresh pass).
  - On each `liveTick` tick, re-evaluates `anyWeekLive(weekIDs)`. If every tracked week has left its live window, stops
    the `liveTick` timer, emits a fresh `event: live-state` (`{"live":false,"deadlineSec":180}`), and arms the standard
    3-minute `idleDeadline` + 15-minute `maxIdleLifetime` timers so a forgotten tab still winds down after games end.
- **When `!live` (or `!opts.ContinuousLive`):** behaves identically to `ServeSlip` (15-minute live window if non-
  continuous, or 3-minute idle deadline + 15-minute hard cap -> `bye`).
- Always closes immediately without `bye` on `r.Context().Done()` or `s.done` (`Stream.Shutdown`).

### 3. Unified Live page, mode-aware cards, and bottom nav

Touch points: `internal/web/live.go`, `internal/web/page.go`, `web/templates/live.html`, and
`web/templates/partials.html`.

Add `TabLive` (`"live"`, label `"Live"`, href `"/live"`) to `navTabs` in `internal/web/page.go`, ordered
`Groups · This week · Live · Pick-Em · Research · Record Book`. Keep the 6-tab bottom bar scannable at 375px width
(`grid-flow-col auto-cols-fr`, tight horizontal padding and crisp labels).

Wire a dedicated `liveHandlers` in `internal/web/routes.go`:

- `GET /live` — full page rendering `live.html` with `data-live-url="/live/events"` (whenever live or upcoming
  locked/pre-reveal slips exist) and `data-next-kickoff` (earliest upcoming scheduled kickoff across tracked slips so
  `app.js` auto-wakes within 6 hours of kickoff).
- `GET /live/panel` — HTMX partial (`hx-trigger="slip-updated from:body, board-updated from:body"`) returning
  `#live-panel` for in-place updates.
- `GET /live/events` — queries `ActiveSlipsForUser(ctx, user.ID)`, collects deduplicated active/upcoming `slipIDs` and
  `weekIDs`, and calls `h.deps.Stream.ServeMany(w, r, slipIDs, weekIDs, live.ServeManyOptions{ContinuousLive: true})`.

```mermaid
flowchart TD
  Req["GET /live or GET /live/panel"] --> Query["ActiveSlipsForUser(user.ID)"]
  Query --> Mode{"Slip mode & reveal state"}
  Mode -->|"Co-Op / Solo & live"| CoopLive["Co-Op / Single-Player card<br/>Group · Hero chart · Live games"]
  Mode -->|"Versus revealed & live"| VersusLive["Versus card<br/>Group · House board · Viewer games"]
  Mode -->|"Locked / pre-reveal"| Upcoming["Upcoming section<br/>Kickoff countdown (picks hidden)"]
  Mode -->|"None live or upcoming"| Empty["Empty state<br/>Links to open slips or This week"]
```

Card and template details:

- **Page header:** `"Live"` title, active live slip count, and the existing live-stream status badge (`LIVE` /
  `Reconnecting…` / `Paused · Resume`) so `app.js` binds automatically.
- **Co-Op and Single-Player live cards:**
  - Compact top bar: group name pill, optional `Single-Player` / `Co-Op` mode chip, slip name linking to `/slips/{id}`,
    and week label.
  - Reuses `slip-live-hero-body` (including the live Hit chance chart and leg toggle chips when snapshots exist;
    `activeSlipChartOverlays` in `app.js` already isolates overlay state by `data-slip-chart="{{.SlipID}}"`).
  - Reuses `live-game-header`, `live-game-progress-bar` (with parlay-aware play timeline dots and play popovers),
    `leg-live-progress-block` (with inline sparklines), and `live-game-plays`.
- **Revealed Versus live cards:**
  - Compact top bar: group name pill, `Versus` chip, slip name linking to `/slips/{id}`, and rule summary.
  - Renders the compact House-anchored live leaderboard (`RankVersus` rows: rank, member or The House, alive/busted
    status, hit count / live Hit chance) followed by only the signed-in viewer's own live game cards when they entered a
    valid ticket (or leaderboard-only if the viewer sat out as DNS). Opponent tickets stay collapsed / one tap away on
    `/slips/{id}` so a multi-player Versus match never buries other live slips on a phone screen.
- **Pre-reveal Versus & upcoming locked slips:**
  - Never calls opponent leg rendering when `!slips.IsVersusRevealed(slip, games, now)`; renders only group badge, slip
    name, `Versus` chip, readiness count (e.g. `3 of 4 ready`), and kickoff `<time>` countdown.
  - Locked pre-kickoff Co-Op / Single-Player slips show group badge, slip name, leg count, and next kickoff `<time>`.
- **Slip-scoped `data-live-key` attributes (`web/templates/partials.html`):**
  - `parlay-prob:{{.SlipID}}`, `leg-stat:{{.LegID}}`, `leg-prob:{{.LegID}}`, and `leg-player-stat:{{.LegID}}` are
    already unique per slip/leg.
  - Update `live-game-header` to accept an optional `SlipID` and prefix `score:`, `clock:`, and `situation:` keys with
    `{{.SlipID}}:` when present so two live slips sharing an NFL game never collide in `app.js`'s flash snapshot map.

### Trade-offs

- **Continuous live stream with live-to-idle wind-down vs. 15-minute live `bye`:** Dropping the 15-minute live cutoff on
  `/live` matches how people watch games on a dedicated live dashboard; rechecking `anyWeekLive` on each 25-second tick
  and transitioning to the 3-minute/15-minute idle deadline guarantees forgotten tabs still scale Cloud Run back to zero
  after the last game finishes.
- **Leaderboard + viewer's own games on Versus cards vs. full `versus-board`:** Showing every opponent's expanded game
  cards would make a 4-person Versus slip dominate the entire page; leading with the House-anchored leaderboard plus the
  viewer's own games keeps multi-slip scanning fast while linking straight to `/slips/{id}` for full opponent details.
- **Reusing existing slip live partials vs. bespoke Live-only templates:** Reusing `slip-live-hero-body`,
  `live-game-header`, `live-game-progress-bar`, `leg-live-progress-block`, and `live-game-plays` keeps parity with the
  slip hub (charts, sparklines, play popovers) with a single source of truth.

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **DB tests (`internal/db/slips_test.go`):**
  - `ActiveSlipsForUser` returns slips across multiple joined groups with accurate `GroupName` and `GroupMemberCount`,
    excludes slips from unjoined groups, and excludes fully settled graded slips with no active games while keeping
    early-busted graded slips that still have live/scheduled games.
- **Stream tests (`internal/live/stream_test.go`):**
  - `ServeMany` fans in `slip:{id}` and `week:{weekID}` events from multiple topics and forwards `slip-updated` /
    `board-updated`.
  - With `ContinuousLive: true`, a live stream sends `live-state` (`live: true, deadlineSec: 0`), does **not** emit
    `bye` past 15 minutes while a week remains live, and calls `liveTick(0, weekID)` once per live week on connect and
    on each tick.
  - When `isLive` flips from `true` to `false` for all tracked weeks, `ServeMany` emits `live-state`
    (`live: false, deadlineSec: 180`), stops `liveTick`, and ends with `bye` once the 3-minute idle deadline (or
    15-minute hard cap) fires.
  - `ServeMany` handles empty inputs (immediate `live-state(false)` + `bye`), `Shutdown` (clean return without `bye`),
    and client disconnect with zero goroutine leaks under `-race`.
- **Handler & template tests (`internal/web/live_test.go`):**
  - `GET /live` and `GET /live/panel` render live Co-Op, Single-Player, and revealed Versus slips from multiple groups
    on one page, including group badges, Hit chance charts/sparklines, House-anchored Versus leaderboards, viewer-only
    Versus game cards (and DNS leaderboard-only fallback), and `/slips/{id}` links.
  - Unjoined group slips never appear on `/live` or subscribe on `/live/events`.
  - Pre-reveal Versus slips appear only in the upcoming section and never leak opponent picks in HTML.
  - Empty state renders upcoming locked/pre-reveal slips before kickoff, and a clean empty message with open-slip /
    `This week` links when none exist.
  - Bottom nav renders six tabs including `Live` with `aria-current="page"` on `/live` (`internal/web/page_test.go`
    updated).
  - Two live slips sharing the same game emit distinct `data-live-key` attributes for `score:`, `clock:`, and
    `situation:`.

## Risks

- **Goroutine leaks in `ServeMany` fan-in:** Forwarder goroutines could block on disconnect or shutdown. Mitigate with a
  `stop` channel closed before unsubscribing, non-blocking sends, and `-race` disconnect tests.
- **Runaway Cloud Run uptime if live-to-idle wind-down fails:** If `ContinuousLive` never rechecked `isLive`, a tab left
  open after Monday Night Football would stay connected indefinitely. Mitigate by rechecking `anyWeekLive` on every
  25-second tick and verifying the transition to `idleDeadline` + `bye` in unit tests.
- **Cross-group or Versus pre-reveal data leak:** A bug in `ActiveSlipsForUser` or `/live` assembly could expose another
  group's slip or an opponent's pre-kickoff Versus picks. Mitigate by enforcing `group_members` in SQL, gating all
  Versus leg/leaderboard rendering on `slips.IsVersusRevealed`, and testing both boundaries directly.
- **Six-tab phone bottom nav crowding & multi-slip HTMX DOM state:** Fitting six tabs at 375px width and keeping chart
  overlay toggles smooth across HTMX swaps are only partially verified by Go handler tests; verify at 375px viewport in
  local dev/sandbox.

## TODO

### Phase 1: Cross-group active slip query and continuous multi-topic SSE stream

Complexity: medium (Coordinates a strict group-scoped SQL query with concurrent multi-topic SSE fan-in, week-level
live-tick deduplication, and live-to-idle state transition with clean goroutine teardown.)

Risk: medium (Enforces the cross-group authorization boundary and governs Cloud Run SSE uptime and wind-down; both are
thoroughly verifiable with Go `-race` unit tests.)

- [x] Add `UserSlipRow` and `ActiveSlipsForUser` to `internal/db/slips.go` (joining `group_members` for strict user
      scoping across all groups and returning group name and member count for active/live-eligible slips) with
      multi-group isolation tests in `internal/db/slips_test.go`.
- [x] Add `ServeManyOptions` and `ServeMany(w, r, slipIDs, weekIDs, opts)` to `internal/live/stream.go` supporting
      multi-slip and multi-week hub subscriptions, deduplicated per-live-week `liveTick(0, weekID)` calls, continuous
      live streaming (`ContinuousLive: true`) with automatic wind-down to idle deadlines once all tracked weeks leave
      their live window, and clean `Shutdown` teardown, with `-race` tests in `internal/live/stream_test.go`.

### Phase 2: Unified Live page, Versus & chart support, bottom nav, and docs

Complexity: medium (Assembles cross-group live cards across Co-Op, Single-Player, and Versus slip modes while preserving
pre-reveal privacy, slip-scoped `data-live-key` attributes, Hit chance charts, HTMX partial swaps, and six-tab
phone-first navigation.)

Risk: medium (Touches primary bottom navigation, adds authenticated live and SSE routes, and enforces Versus pre-reveal
privacy; Go handler tests verify HTML, auth, privacy, and SSE wiring while six-tab 375px layout and multi-slip HTMX
swaps rely partially on browser behavior.)

- [x] Add `TabLive` (`Live` -> `/live`) to `internal/web/page.go` (updating `internal/web/page_test.go` and keeping the
      six-tab bottom bar scannable at 375px in `web/templates/layout.html`), add optional `SlipID` prefixing to
      game-header `data-live-key` attributes in `web/templates/partials.html`, and implement `GET /live`,
      `GET /live/panel`, and `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go`) with
      `web/templates/live.html` covering Co-Op/Single-Player live cards (with Hit chance chart and sparklines), revealed
      Versus cards (House-anchored leaderboard + viewer's live games / DNS fallback), upcoming locked and pre-reveal
      Versus cards, empty state, and handler/privacy tests in `internal/web/live_test.go`.
- [x] Update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and
      `docs/reference/routes.md` to document the cross-group `/live` page, `/live/events` multi-slip stream, and
      continuous live-window streaming with idle wind-down.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
