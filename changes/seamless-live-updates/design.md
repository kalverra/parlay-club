# Design: Seamless live score, stat, and pre-game odds updates

## Context

Live updates currently flow through four packages:

- `internal/live` holds the in-memory topic `Hub` (`slip:{id}`, `week:{weekID}`) and `Stream.ServeSlip`, which serves
  `GET /slips/{id}/events`. Today `ServeSlip` enforces two deadlines (`liveDeadline = 15m` fixed when `IsLive(weekID)`
  is true; `idleDeadline = 3m` reset by events otherwise) and runs `WithLiveTick` every 25s when `IsLive` is true.
- `internal/refresh` owns `LiveWindow` (true when any game is `LIVE` or kicks off within 30 minutes), `KickLive` /
  `SyncLive` (free ESPN scoreboard, live slip-game summaries, and auto-grading at a 20s fast age), and `KickPickLines` /
  `KickPickGame` (Parlay API lines at 15m game-day staleness and 50-credit floor; props at 30m and 150-credit floor).
- `internal/web` serves `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/pick`, and `/slips/{id}/events`, rendering
  `data-live-url` on `OPEN` and `LOCKED` slips (omitted for `GRADED` slips) and `data-live-mode` on slip pages.
- `web/static/app.js` manages one `EventSource` per page, dispatches `slip-updated` and `board-updated` HTMX events,
  closes on tab hide or 3 minutes of user inactivity (`liveIdleTimeoutMs`), and triggers `window.location.reload()` when
  `data-live-mode` changes across a `#slip-panel` swap.

```mermaid
flowchart LR
  Page["Slip or Pick Page (app.js)"] -->|"GET /slips/{id}/events"| Web["internal/web (events)"]
  Web --> Stream["internal/live (Stream.ServeSlip)"]
  Stream -->|"25s if IsLive"| Refresh["internal/refresh (KickLive)"]
  Refresh -->|"free ESPN only"| DB[("SQLite")]
  DB -->|"Publish slip:{id} / week:{weekID}"| Hub["internal/live (Hub)"]
  Hub --> Stream
  Stream -->|"slip-updated / board-updated / bye"| Page
```

Constraints that must hold:

- Single Cloud Run instance with scale-to-zero: hidden tabs must close their stream immediately, and no background cron
  or global poller may run when nobody is viewing.
- Free-tier credit floors: Parlay API (1,000 credits/month) keeps its 50-credit lines floor (`OddsLinesFloor`) and
  150-credit props floor (`OddsPropsFloor`); The Odds API (500 credits/month) spends zero credits on pick-time ticks.
- Sandbox mode omits periodic ticks (`WithLiveTick` and the new pre-game tick) so its frozen clock and replay transport
  never drift.
- Theme tokens: all visual feedback must use semantic CSS custom properties (`--accent`, `--accent-soft`, `--positive`,
  `--warning`) so Paper & Turf, RedZone, and 90s Almanac stay consistent.

## Approach

### 1. Stream mode, `live-state` handshake, and pre-game odds tick

Extend `live.Stream` with two capabilities while keeping `ServeSlip` backward-compatible for existing callers:

- **`live-state` initial frame:** Immediately after flushing SSE headers on connect, `ServeSlip` writes
  `event: live-state\ndata: {"live":<bool>,"deadlineSec":<int>}\n\n`. This tells the browser whether the server placed
  the stream in its live window (15m) or idle window (3m), eliminating guesswork on the client.
- **Pre-game odds tick (`WithPreGameOddsTick`):** Add `WithPreGameOddsTick(interval time.Duration, fn PreGameTick)` and
  a `ServeSlipOptions{PreGameOdds bool}` entry point (`ServeSlipWithOptions`).
  - `web/templates/pick.html` sets `data-live-url="/slips/{id}/events?mode=pick"` when the slip is `OPEN` (and keeps
    `/slips/{id}/events` for `LOCKED` pick boards and slip pages).
  - `slipHandlers.events` enables `PreGameOdds: true` only when `slip.Status == db.SlipOpen` and
    `r.URL.Query().Get("mode") == "pick"`.
  - Inside `ServeSlipWithOptions`, when `PreGameOdds` is true and a pre-game tick is configured, a timer fires every 60
    seconds (not on connect, because `GET /slips/{id}/pick` already calls `KickPickLines`) and invokes
    `refresher.KickPickLines(context.Background(), weekID)`.
  - `KickPickLines` already deduplicates via `singleflight`, short-circuits in SQLite while `odds:lines` is fresh (15m
    on game day / within 2h of kickoff, 2h otherwise), skips once every game has kicked off, enforces `OddsLinesFloor`,
    and publishes `week:{weekID}` -> `board-updated` only when rows change.

```mermaid
sequenceDiagram
  participant B as Browser (Pick Board / Live Slip)
  participant W as web.slipHandlers.events
  participant S as live.Stream
  participant R as refresh.Service

  B->>W: GET /slips/{id}/events?mode=pick
  W->>S: ServeSlipWithOptions(slipID, weekID, PreGameOdds=slip.Open && mode=="pick")
  S-->>B: event: live-state {"live":false,"deadlineSec":180}
  loop Every 60s while OPEN pick stream is open
    S->>R: KickPickLines(weekID)
    Note over R: singleflight + 15m stale check + 50-credit floor
    R-->>S: week:{weekID} (only if odds rows changed)
    S-->>B: event: board-updated {}
  end
```

**Trade-off (game lines only on periodic tick):** Periodic pre-game ticks refresh game lines (`KickPickLines`, 3 credits
per 15 min) rather than per-game props (`KickPickGame`). Keeping the `EventSource` URL independent of the selected game
avoids tearing down and reconnecting the SSE stream on every game switch and protects the 150-credit `OddsPropsFloor`.
Selecting a game or tapping "Refresh odds" continues to refresh that game's props on demand.

### 2. Live-aware client lifecycle, status pill, and kickoff wake-up

Replace the unconditional 3-minute client idle kill with a live-aware state machine in `web/static/app.js`:

```mermaid
stateDiagram-v2
  [*] --> Connecting: page load (visible)
  Connecting --> Live: event live-state (live=true)
  Connecting --> Active: event live-state (live=false)
  Connecting --> Reconnecting: EventSource error
  Live --> Paused: event bye (15m server cap)
  Live --> Hidden: tab hidden / pagehide
  Active --> Paused: 3m inactivity OR event bye
  Active --> Hidden: tab hidden / pagehide
  Paused --> Connecting: tap resume pill / focus / interaction
  Hidden --> Connecting: tab visible (triggers refresh)
  Reconnecting --> Live: event live-state (live=true)
  Reconnecting --> Active: event live-state (live=false)
```

- **No silent 3-minute freeze during live games:** When `live-state` reports `live: true`, `app.js` clears and
  suppresses the 3-minute inactivity timer on visible tabs. The stream stays open hands-free until the tab hides or the
  server's 15-minute `bye` deadline fires.
- **Explicit status pill (`[data-live-status]`):**
  - Live slip header (`partials.html`) and pick board header (`pick.html`) render a compact status control showing
    `LIVE` (or `Auto-updating` on the pick board) when connected, `Reconnecting…` on transient drop, and an interactive
    `Paused · Resume` button (`[data-live-resume]`) when paused.
  - Clicking `[data-live-resume]` calls `resumeLive()`, immediately reopening the stream and refetching partials.
  - After every `htmx:afterSwap`, `app.js` re-applies the current connection state to `[data-live-status]` so swapped
    partials never reset the badge.
- **Kickoff wake-up and in-place shell swap:**
  - `internal/web` computes `NextKickoffISO` (the earliest upcoming `SCHEDULED` kickoff among the slip's legs when
    `LockedIn && !LiveMode`) and renders `data-next-kickoff` on `<section>` in `slip.html`.
  - When `data-next-kickoff` is within 6 hours in the future, `app.js` schedules one `setTimeout` for `kickoff + 2s`. On
    fire (while visible), it reopens the SSE stream (so the server enters `IsLive` and starts its 25s ESPN tick) and
    triggers `slip-updated`.
  - Wrap slip content inside `<div id="slip-shell">` in `slip.html`. When a `#slip-panel` swap detects a
    `data-live-mode` change, `app.js` updates `data-live-mode` on the outer `<section>` and swaps `#slip-shell` via
    `htmx.ajax` (`target: "#slip-shell"`, `select: "#slip-shell"`, `swap: "outerHTML"`) instead of
    `window.location.reload()`, avoiding a full-page flash and keeping the `EventSource` connected.

### 3. Brief 0.5–1s fade-out highlight on changed values

Detect and highlight changed odds, scores, and live stats purely on the client around HTMX swaps—with zero extra server
state and zero false flashes on navigation:

```mermaid
flowchart LR
  Before["htmx:beforeSwap on board/panel"] --> Snap["Snapshot Map(data-live-key -> text)"]
  Swap["HTMX swaps DOM"] --> After["htmx:afterSwap"]
  Snap --> After
  After --> Diff{"prev !== undefined && prev !== next?"}
  Diff -->|"yes"| Flash["Add .live-flash (850ms ease-out fade)"]
  Diff -->|"no (first load or new game)"| Skip["No flash"]
  Flash --> End["animationend -> remove .live-flash"]
```

- Tag dynamic value elements with `data-live-key="<stable-id>"` in `web/templates/partials.html`:
  - Pick-board odds/line cells (`pick:{gameID}:{market}:{selectionKey}:{book}` or matching row identity).
  - Live slip game scores/clocks (`score:{gameID}`), leg live stats (`leg-stat:{legID}`), leg live hit %
    (`leg-prob:{legID}`), and parlay live hit % (`parlay-prob:{slipID}`).
- Add `@keyframes live-flash` and `.live-flash` in `web/tailwind/input.css` (850ms `ease-out` from `var(--accent-soft)`
  with a subtle `var(--accent)` outline/box-shadow fading to transparent, disabled under
  `@media (prefers-reduced-motion: reduce)`), then run `go generate ./...` to rebuild `web/static/app.css`.

## Verification

- Run `go generate ./... && golangci-lint run ./... && go test -race ./...` after implementation.
- **SSE & pre-game tick tests (`internal/live`, `internal/web`):**
  - `ServeSlip` emits `event: live-state` with accurate `live` and `deadlineSec` on connect.
  - `GET /slips/{id}/events?mode=pick` triggers `PreGameOdds` tick on `OPEN` slips, never on `LOCKED` or `GRADED` slips,
    never without `mode=pick`, and stops cleanly on client disconnect, `bye`, or `Shutdown`.
  - Repeated pre-game ticks inside the 15-minute staleness window make zero upstream Parlay API calls; below
    `OddsLinesFloor` (50 credits) they make zero paid calls; The Odds API is never called.
- **Client lifecycle & kickoff transition tests (`internal/web`):**
  - `LOCKED` pre-kickoff slip renders `data-next-kickoff`; `LIVE` and `GRADED` slips omit it.
  - Live header and pick board render `[data-live-status]` and `#slip-shell`.
  - `app.js` static assertions verify `live-state` handling, live-mode idle suppression, `[data-live-resume]` wiring,
    `#slip-shell` swap on mode flip (no `window.location.reload()`), and `data-live-key` diffing with `.live-flash`.
- **Manual phone-width (375px) & sandbox check:**
  - Verify Live header pill fits without wrapping or overflow on 375px across all three themes.
  - Verify a changed odd/score flashes smoothly for ~0.85s on swap, while switching games or tabs causes zero flashes.

## Risks

- **Cloud Run idle billing if streams stay open too long:** Mitigated by keeping the 15-minute server `liveDeadline` cap
  and immediate close on `visibilitychange` (hidden) and `pagehide`. We would notice via Cloud Run active instance-time
  metrics.
- **Parlay API credit burn from pre-game ticks:** Mitigated by gating `PreGameOdds` strictly to `OPEN` slips with
  `mode=pick`, calling `KickPickLines` (lines only, 15m staleness, `singleflight`, 50-credit floor), and omitting the
  tick in sandbox mode. Worst case is 3 credits per 15 min while someone actively views an open pick board.
- **HTMX swap racing with `#slip-shell` or status pill:** Mitigated by `hx-sync="this:drop"` on `#slip-panel` and
  re-applying client connection state to `[data-live-status]` on every `htmx:afterSwap`.
- **False flashes on game/filter switches:** Mitigated by requiring `prev !== undefined && prev !== next` on
  `data-live-key` snapshots scoped to the swap target.

## TODO

### Phase 1: Server live-state handshake and pre-game odds SSE tick

Complexity: medium (coordinates SSE stream options, refresh gating, and server wiring across `internal/live`,
`internal/web`, and `cmd/server` while preserving shutdown drain and credit-floor invariants)

Risk: medium (touches SSE connection lifecycle and metered Parlay API pre-game triggers where mis-gating could spend
extra credits or hold streams open)

- [x] Extend `internal/live` (`Stream`) to emit `event: live-state` (`{"live":bool,"deadlineSec":int}`) on connect and
      add `WithPreGameOddsTick` + `ServeSlipWithOptions` (`PreGameOdds bool`) with fake-clock unit tests covering live
      vs. idle state, pre-game tick firing, and cleanup on disconnect, `bye`, and `Shutdown`.
- [x] Wire `mode=pick` on `OPEN` slip pick-board `LiveURL` in `internal/web`, enable `PreGameOdds` in
      `slipHandlers.events` only for `OPEN` slips with `mode=pick`, register `WithPreGameOddsTick(60*time.Second, ...)`
      calling `KickPickLines` in `cmd/server` (omitted in sandbox mode), and add handler/integration tests confirming
      gating and zero extra upstream calls inside the staleness window.

### Phase 2: Live-aware client idle policy, status pill, and kickoff wake-up

Complexity: medium (coordinates browser EventSource state machine, HTMX swap lifecycle, and template markers across slip
and pick pages)

Risk: medium (browser-side timer, visibility, and HTMX swap interactions are only partially exercised by Go unit tests,
and an unclosed stream on hidden tabs would affect Cloud Run scale-to-zero)

- [x] Update `web/static/app.js` to handle `event: live-state`, suppress the 3-minute inactivity timer when `live: true`
  on a visible tab (still closing on hidden/`pagehide` and server `bye`), render and sync `[data-live-status]` /
  `[data-live-resume]` states (`LIVE` / `Auto-updating`, `Paused · Resume`, `Reconnecting…`) in `partials.html` and
  `pick.html`, and add template/static tests.
- [x] Emit `data-next-kickoff` on pre-kickoff `LOCKED` slips in `internal/web/slips.go` and `web/templates/slip.html`,
  wrap slip content in `#slip-shell`, schedule kickoff wake-up and `#slip-shell` in-place mode swaps in `app.js`
  (replacing `window.location.reload()`), and update/add tests in `internal/web`.

### Phase 3: Brief fade-out highlight on changed odds, scores, and stats

Complexity: low (local template tagging, CSS keyframe token styling, and a self-contained `htmx:beforeSwap` /
`htmx:afterSwap` diff helper)

Risk: low (purely visual enhancement with zero server-state or billing impact; mistakes are immediately visible and
trivial to revert)

- [x] Add `data-live-key` attributes to pick-board odds/line cells and live slip score, stat, and probability elements
      in `web/templates/partials.html`, add the 850ms `.live-flash` keyframe animation (with `prefers-reduced-motion`
      guard) in `web/tailwind/input.css`, regenerate `web/static/app.css`, implement the swap diff in
      `web/static/app.js`, and add template and static assertions.
- [x] Docs: update `docs/concepts/live-updates.md`, `docs/concepts/data-refresh.md`, and `docs/reference/routes.md` to
  document `event: live-state`, `?mode=pick` pre-game odds ticks, live-aware idle/pause pill, kickoff wake-up, and
  change highlights.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
