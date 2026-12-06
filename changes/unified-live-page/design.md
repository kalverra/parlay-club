# Design: Unified Live page across all groups and slips

## Context

Today every slip surface is scoped to a single active group chosen by `groups.Scope` (stored in the `pc_group` cookie).
The bottom navigation bar in `internal/web/page.go` has four tabs (`Groups`, `This week`, `Research`, `Record Book`),
and live tracking only exists on an individual slip page (`GET /slips/{id}`), backed by a single-slip SSE stream
(`GET /slips/{id}/events`).

Key existing pieces we can reuse directly:

- **Group membership & authorization:** `groups.Memberships(ctx)` (and `store.GroupsForUser`) already lists every group
  the signed-in user belongs to. `loadSlip` on `GET /slips/{id}` already accepts any slip in a group the user belongs to
  and updates the `pc_group` cookie automatically.
- **Live mode & view builders:** `internal/web/slips.go` already computes `slipLiveMode`, `buildLiveGames` (which, after
  `live-timeline-play-impact`, includes parlay-aware timeline dots and play popovers), and `progress.EvaluateSlip`.
- **Week-wide free live sync:** `internal/refresh/live.go` already supports `KickLive(0, weekID)` to sync ESPN
  scoreboard, live box scores, and auto-grading for a whole week without paid API calls.
- **Hub & client SSE:** `internal/live/hub.go` fans out `slip:{id}` and `week:{weekID}` signals. `web/static/app.js`
  already connects to any element carrying `data-live-url`, listens for `live-state`, `slip-updated`, `board-updated`,
  and `bye`, enforces tab-hide disconnect and idle pause, and animates `[data-live-key]` changes.

Constraints to keep:

- **Single Cloud Run instance & SSE billing:** The Live page must open **one** `EventSource`, never one per slip card,
  and must honor the same 15-minute live deadline, 3-minute idle deadline, `bye` pause, tab-hide close, and graceful
  `Stream.Shutdown` behavior as `ServeSlip`.
- **Strict group-membership isolation:** Cross-group queries must filter strictly by the signed-in user's group
  memberships so no slip from an unjoined group is ever returned or subscribed to.
- **Zero paid API calls:** Visiting `/live` or holding `/live/events` open only triggers free ESPN live sync
  (`KickLive(0, weekID)`).

## Approach

### 1. Cross-group live slip query (`internal/db/slips.go`)

Add a focused store query that returns all non-archived candidate slips across every group the signed-in user belongs to
(for active/recent weeks), along with each slip's group name:

```go
type UserSlipRow struct {
    Slip      Slip
    GroupName string
}

func (s *Store) ActiveSlipsForUser(ctx context.Context, userID int64) ([]UserSlipRow, error)
```

Query joins `slips` → `group_members` (`gm.user_id = ?`) → `groups` (`g.id = slips.group_id`) → `weeks`
(`w.id = slips.week_id`), returning slips where `slips.status IN ('OPEN', 'LOCKED')` OR `slips.status = 'GRADED'` with
at least one leg whose game is still `LIVE` or `SCHEDULED` (matching `slipLiveMode`'s early-bust rule). Orders by
`w.season DESC, w.week_number DESC, slips.created_at DESC`.

This keeps the SQL simple, strictly scoped to `group_members.user_id = ?`, and avoids N+1 queries across groups. From
the returned rows, batch-load legs (`LegsForSlips`), games (`GamesForWeek` per distinct `WeekID`), and slip members.

### 2. Multi-topic SSE stream (`internal/live/stream.go`)

Add a `ServeMany` method on `live.Stream` alongside `ServeSlipWithOptions` (sharing the same framing, timer, deadline,
ping, and shutdown helpers so there is no duplicated event loop):

```go
func (s *Stream) ServeMany(
    w http.ResponseWriter,
    r *http.Request,
    slipIDs []int64,
    weekIDs []int64,
)
```

```mermaid
flowchart LR
  Page["/live page<br/>data-live-url='/live/events'"] -->|"1 EventSource"| Handler["GET /live/events"]
  Handler -->|"ActiveSlipsForUser"| IDs["Deduplicated slipIDs + weekIDs"]
  IDs --> ServeMany["live.Stream.ServeMany"]
  ServeMany -->|"Subscribe slip:{id}"| Hub["live.Hub"]
  ServeMany -->|"Subscribe week:{weekID}"| Hub
  ServeMany -->|"any IsLive(weekID)?"| Deadlines["15m live / 3m idle + bye"]
  ServeMany -->|"live: on connect + 25s"| Tick["liveTick(0, weekID)<br/>per live weekID"]
  Hub -->|"slip-updated / board-updated"| Page
```

How `ServeMany` works:

- Deduplicates `slipIDs` and `weekIDs`.
- Subscribes to every `slip:{id}` and `week:{weekID}` topic on `s.hub`, merging signals into two single-buffered
  channels (`slipUpdates` and `weekUpdates`) via lightweight forwarders cancelled on exit, or subscribing through a
  small helper that unsubscribes every topic on `defer`.
- Evaluates `live`: `true` if `s.isLive != nil` and **any** `weekID` in `weekIDs` returns `s.isLive(weekID) == true`.
- Sends the standard `event: live-state` handshake frame with `{"live":<bool>,"deadlineSec":<int>}` so
  `web/static/app.js` handles deadlines, status badge, pause/resume, and visibility close with zero client-side special
  cases.
- When `live && s.liveTick != nil`, calls `s.liveTick(0, weekID)` on connect and every `s.liveTickEvery` (25s) for each
  live `weekID` (typically just 1). Because `KickLive(0, weekID)` already syncs the whole week with a 20s staleness
  window, multiple slips in the same week share one ESPN refresh pass.
- If `len(slipIDs) == 0 && len(weekIDs) == 0`, sends `event: live-state` (`live: false`) followed by `event: bye` and
  returns immediately so an empty Live page never holds a stream open.

### 3. Unified Live page & routes (`internal/web/live.go`, `internal/web/page.go`, `web/templates/live.html`)

Add a `TabLive` (`"live"`, label `"Live"`, href `"/live"`) to `navTabs` in `internal/web/page.go`, positioned right
after `This week` (`Groups · This week · Live · Research · Record Book`).

Routes registered in `slipHandlers.Routes` (or a dedicated `liveHandlers` wired in `NewWithDeps`):

- `GET /live` — full page rendering `live.html` with `data-live-url="/live/events"` (when there are live or upcoming
  locked slips) and `data-next-kickoff` (earliest upcoming scheduled kickoff across those slips so `app.js` wakes the
  stream automatically at kickoff).
- `GET /live/panel` — HTMX partial (`hx-trigger="slip-updated from:body, board-updated from:body"`) returning just the
  live parlays container `#live-panel` for seamless in-place refreshes without page flicker.
- `GET /live/events` — resolves the user's active slip IDs and week IDs via `ActiveSlipsForUser` and delegates to
  `h.deps.Stream.ServeMany(w, r, slipIDs, weekIDs)`.

```mermaid
flowchart TD
  Req["GET /live or GET /live/panel"] --> Query["ActiveSlipsForUser(user.ID)"]
  Query --> Partition["Partition slips using slipLiveMode"]
  Partition -->|"LiveMode == true"| LiveList["Live parlays section<br/>sorted: live games first, then kickoff"]
  Partition -->|"Locked, upcoming kickoff"| UpList["Upcoming locked slips section<br/>compact cards with kickoff countdown"]
  Partition -->|"None live & none locked"| Empty["Empty state<br/>link to open slips or This week"]
  LiveList --> Card["Live parlay card<br/>Group badge · Slip link · Hero progress · LiveGameGroups"]
```

**Card layout (phone-first):**

- Page header: `"Live"` title, count of active live parlays, and the existing live-stream status pill (`LIVE` /
  `Reconnecting…` / `Paused · Resume`) so `app.js` binds to it automatically.
- Each live parlay card renders:
  - Compact top bar: group name pill (e.g. `Sunday Boys`), slip name linking to `/slips/{id}`, week label, and quick
    arrow to open the full slip hub.
  - Combined parlay progress hero (reusing `slip-live-hero-body` with unique `data-live-key` prefixes per slip ID).
  - Live game cards (reusing `live-game-header`, `live-game-progress-bar` with interactive parlay-aware play dots, leg
    rows with live progress bars, and `live-game-plays`).
- Below live parlays (or as the main content when none are live):
  - **Upcoming locked slips** (if any): compact cards showing group badge, slip name, leg count, and next kickoff
    `<time>` countdown.
  - **Empty state** (when neither live nor upcoming locked slips exist): friendly message ("No live parlays right now")
    with quick links to any open slips awaiting picks or back to `This week`.
- Ensure all `data-live-key` attributes on `/live` are scoped by slip ID (e.g. `slip-{id}-game-{gid}-score` or existing
  per-leg/per-slip keys) so `[data-live-key]` flash snapshots in `app.js` never collide when two parlays share the same
  NFL game.

### Trade-offs

- **One `/live/events` stream vs. per-card `EventSource`:** One stream avoids browser connection caps, halves keep-alive
  traffic, deduplicates week-level ESPN ticks, and reuses `app.js`'s single-stream lifecycle untouched.
- **Reusing existing slip live templates vs. a bespoke compact card:** Reusing `slip-live-hero-body`,
  `live-game-header`, `live-game-progress-bar`, `leg-live-progress-block`, and `live-game-plays` guarantees parity with
  the slip hub (including parlay-aware play popovers) and keeps template maintenance in one place.

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **DB tests (`internal/db/slips_test.go`):**
  - `ActiveSlipsForUser` returns slips across multiple groups the user belongs to, includes group names, excludes slips
    from groups the user does not belong to, and excludes fully settled graded slips with no active games.
- **Stream tests (`internal/live/stream_test.go`):**
  - `ServeMany` receives signals from multiple `slip:{id}` and `week:{weekID}` topics and forwards `slip-updated` /
    `board-updated`.
  - `ServeMany` selects the 15-minute live deadline when any subscribed week is live and calls `liveTick(0, weekID)`
    once per live week on connect and on tick.
  - `ServeMany` enforces idle deadline (`bye`), live deadline (`bye`), `Shutdown` (clean return without `bye`), and
    immediate `bye` when given no slips/weeks.
  - No goroutine leaks under `-race` when clients disconnect or shutdown fires.
- **Handler & template tests (`internal/web/live_test.go`):**
  - `GET /live` and `GET /live/panel` render live parlays from two different groups on one page with group badges,
    progress heroes, game timelines, and `/slips/{id}` links.
  - Slips from an unjoined group never appear on `/live` and are never subscribed by `/live/events`.
  - Empty state renders upcoming locked slips when games have not kicked off, and the clean no-live-parlays state when
    none exist.
  - Bottom nav renders the `Live` tab with `aria-current="page"` on `/live`.
  - `data-live-key` attributes remain unique when two live slips include the same game.

## Risks

- **Goroutine leaks in `ServeMany` multi-topic fan-in:** If forwarder goroutines block on a closed or unread channel
  when the HTTP client disconnects, they could leak on the single Cloud Run instance. Mitigate by using a `stop` channel
  closed before unsubscribing, non-blocking sends (`select` with `default` or `<-stop`), and `-race` disconnect tests.
- **Cross-group data leak:** A bug in `ActiveSlipsForUser` or `/live/events` could expose another group's slip. Mitigate
  by enforcing `JOIN group_members gm ON gm.group_id = s.group_id AND gm.user_id = ?` in SQL and testing multi-user
  group isolation directly.
- **`data-live-key` collisions across slips sharing a game:** Two live parlays both having legs in `BUF @ MIA` would
  collide if keys only used `gameID`. Prefixing game-level keys with `slipID` (or keeping keys unique per card) prevents
  false flashes.

## TODO

### Phase 1: Cross-group live slip query and multi-topic SSE stream

Complexity: medium (Spans storage query design with strict group-membership filtering and concurrent multi-topic SSE
fan-in with clean goroutine teardown and week-level live-tick deduplication.)

Risk: medium (Authorization boundary on cross-group slip queries and SSE lifecycle/goroutine cleanup on a single Cloud
Run instance; both are thoroughly verifiable with `-race` unit tests.)

- [ ] Add `UserSlipRow` and `ActiveSlipsForUser` to `internal/db/slips.go` (joining `group_members` for strict user
      scoping across all groups and returning group names for active/live-eligible slips) with multi-group isolation
      tests in `internal/db/slips_test.go`.
- [ ] Add `ServeMany(w, r, slipIDs, weekIDs)` to `internal/live/stream.go` supporting multi-slip and multi-week hub
      subscriptions, deduplicated per-live-week `liveTick(0, weekID)` calls, standard live/idle `bye` deadlines, and
      clean `Shutdown` teardown, with `-race` tests in `internal/live/stream_test.go`.

### Phase 2: Unified Live page, bottom navigation tab, and docs

Complexity: medium (Coordinates cross-group live view assembly reusing existing progress and timeline builders, unique
`data-live-key` scoping across slips sharing games, HTMX partial swaps, and bottom-bar navigation updates.)

Risk: medium (Touches primary bottom navigation and adds a new authenticated page + SSE route; handler tests verify
HTML, auth, and SSE wiring, while multi-slip HTMX refresh UX relies partially on browser behavior.)

- [ ] Add `TabLive` (`Live` -> `/live`) to `internal/web/page.go`, implement `GET /live`, `GET /live/panel`, and
      `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go`), and create
      `web/templates/live.html` reusing the slip live hero, game card, and parlay-aware timeline partials with
      slip-scoped `data-live-key` attributes, upcoming-locked and empty states, and handler tests in
      `internal/web/live_test.go`.
- [ ] Update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and
  `docs/reference/routes.md` to document the cross-group `/live` page and `/live/events` multi-slip stream.
