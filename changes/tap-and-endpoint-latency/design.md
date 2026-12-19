# Design: Cut tap latency, SQLite write stalls, and blocking prop fetches

## Key decisions

- **Approach:**
  1. Split SQLite transaction wait time (`BeginTx`) from execution time (`fn` + `Commit`), label every transaction via
     `TxNamed`, chunk `UpsertOdds` into 250-row transactions, and serialize heavy background refresh DB writes behind a
     write gate while keeping upstream HTTP fetches concurrent.
  2. Scope `oddsCache` invalidation to affected `weekID`s for `UpsertOdds` (falling back to full invalidation for global
     mutations like player-match backfills and game cleanup).
  3. Make `GET /games/{id}/props` non-blocking: kick off a singleflight background prop sync (`KickGameProps`), return
     immediately with an inline loading banner when `?slip=` is set (and cached props + loading notice when standalone),
     and let the existing `publishWeek` -> SSE `board-updated` path refresh the board when props land.
  4. Wrap `highlights`, `pickDock`, and `games.props` in the existing `PhaseTimings` helpers (`AddDBTiming`,
     `AddBoardTiming`, `renderPartialCtx` / `AddRenderTiming`).
  5. Add immediate HTMX tap feedback (`htmx-request` / `hx-indicator`) and stable-height loading states on
     `/pick/results`, `/pick/detail`, and the "Load them" props triggers using existing semantic CSS tokens.
  - **Ruled out:** Raising Cloud Run `min-instances`, adding Redis/Memorystore, rewriting the pick board in client-side
    JS, or polling for prop completion.
- **Touches:** `internal/db` (transaction logging, chunked odds upsert, week-scoped `oddsCache`), `internal/refresh`
  (background write serialization, `KickGameProps`), `internal/web` (`games.go`, `slips.go`, `pick.go`, `timing.go`),
  `web/templates/partials.html`, `web/tailwind/input.css` + generated `web/static/app.css`, and living docs for the
  async `GET /games/{id}/props` flow (`docs/reference/routes.md`, `docs/concepts/slips.md`,
  `docs/concepts/data-refresh.md`). Must not change: SQLite single-writer invariant, analyzer grading rules, odds API
  credit floors, or `POST /research/games/{id}/props` / `POST /players/{playerID}/props` explicit sync behavior.
- **Done when:**
  - `GET /games/{id}/props?slip=<id>` returns in <50ms with an inline "Loading props…" state and refreshes the pick
    board over SSE `board-updated` once `SyncGameProps` completes.
  - `slow sqlite tx` logs include `op`, `wait_ms`, and `exec_ms`; chunked `UpsertOdds` and serialized background refresh
    writes pass concurrent `-race` stress tests without `SQLITE_BUSY` or deadline errors.
  - Writing odds for week A leaves week B's `OddsForWeek` entry warm in `oddsCache`.
  - `GET /slips/{id}/highlights`, `GET /slips/{id}/pick/dock`, and `GET /games/{id}/props` report non-zero `db_ms` and
    `render_ms` in `PhaseTimings` (and near-zero `other`).
  - Pick-board search, category/game tab taps, and "Load them" buttons visibly enter a loading state immediately on
    press without layout shift.

## Context

The app runs on a single Cloud Run instance backed by one SQLite file in WAL mode:

- **Storage (`internal/db`):** `db.Open` caps the writer `*sql.DB` at `SetMaxOpenConns(1)` with `_txlock=immediate` and
  `busy_timeout(5000)`. `NewStore` opens a separate 4-connection `query_only=ON` read pool (`readDB`) for reads outside
  a transaction. `Store.Tx` starts its timer before `s.db.BeginTx`, so any goroutine queued behind a long write
  transaction (such as a 5–7s `UpsertOdds` over thousands of rows) logs its entire queue wait as `slow sqlite tx`
  without naming the caller.
- **Odds cache (`internal/db/store.go`, `odds.go`, `players.go`, `games.go`):** `oddsCache` caches `OddsForWeek` results
  by `weekID`, guarded by a monotonic `version` (`Store.OddsVersion()`). Any committed write that sets `txOddsDirty`
  (`UpsertOdds`, `SaveManualPlayerMatch`, game deletion) calls `oddsCache.invalidate()`, which calls `clear(c.byWeek)`
  across every week.
- **Refresh (`internal/refresh`):** `runBoundedSources` executes stale sources (ESPN rosters, summaries, weather, game
  logs, odds) across concurrent workers. HTTP fetches and SQLite transactions run inside the same worker loop, so a
  burst of 10–20 concurrent ESPN sources all hit `s.store.Tx` at once, queueing on the single writer connection and
  occasionally timing out (`context deadline exceeded` / `SQLITE_BUSY`). `Service` already has `kickAsync`, `kickPick`,
  singleflight deduplication, and `publishWeek` (which emits SSE `board-updated` to active slip and week streams).
- **Web handlers & timing (`internal/web`):** `PhaseTimings` (`timing.go`) tracks `dbNS`, `boardNS`, and `renderNS` per
  request. `pickPageData`, `pickSlateData`, and `pickDetailData` record `AddDBTiming` and `AddBoardTiming`, while
  `pickDock` (`pick.go`), `highlights` (`slips.go`), and `games.props` (`games.go`) do not wrap their DB/render calls
  (`games.props` and `highlights` call `renderPartial` without context timing).
- **Game props UX (`internal/web/games.go`, `web/templates/partials.html`):** Both the pick slate card and pick detail
  header render a "Load them" button with `hx-get="/games/{{.ID}}/props?slip={{.SlipID}}"` and `hx-swap="none"`.
  `games.props` calls `Refresh.SyncGameProps(r.Context(), gameID)` inline, holding the HTTP request for 3.9–4.8s before
  returning an empty body with `Hx-Trigger: board-updated`.

### Before

```mermaid
flowchart TD
  subgraph Refresh["internal/refresh (runBoundedSources)"]
    W1["Worker 1 (HTTP + Tx)"]
    W2["Worker 2 (HTTP + Tx)"]
    WN["Worker N (HTTP + Tx)"]
  end

  subgraph DB["internal/db (MaxOpenConns=1 writer)"]
    TX["Store.Tx (unlabelled, wait+exec combined)"]
    UPSERT["UpsertOdds (1 giant tx for all rows)"]
    CACHE["oddsCache (clear all weeks on any write)"]
  end

  subgraph Web["internal/web"]
    PROPS["GET /games/{id}/props (blocks on SyncGameProps)"]
    PICK["pickDock / highlights (missing PhaseTimings)"]
  end

  W1 & W2 & WN -->|"stampede writer conn"| TX
  UPSERT -->|"holds writer 5-7s"| TX
  TX -->|"clear(byWeek)"| CACHE
  PROPS -->|"blocks ~4s"| W1
```

## Approach

### 1. SQLite transaction attribution, chunked upserts, and serialized background writes

Add `Store.TxNamed(ctx context.Context, op string, fn func(*Store) error) error` in `internal/db/store.go` and have
`Store.Tx` delegate to `TxNamed(ctx, "tx", fn)`. Inside `TxNamed`:

- Measure `waitElapsed := time.Since(waitStart)` around `s.db.BeginTx(ctx, nil)`.
- Measure `execElapsed := time.Since(execStart)` around `fn(txStore)` + `tx.Commit()`.
- When `waitElapsed + execElapsed >= slowQueryThreshold`, log `"slow sqlite tx"` with `op`, `duration_ms` (total),
  `wait_ms`, and `exec_ms`.
- Update all `internal/db` and `internal/refresh` `Tx` call sites to use `TxNamed` with short snake_case names (e.g.
  `upsert_odds`, `upsert_roster`, `set_game_summary`, `record_sync`, `save_player_match`, `create_slip`).

Chunk `Store.UpsertOdds` (`internal/db/odds.go`) when called outside an existing transaction (`s.tx == nil`): split
`rows` into slices of at most `upsertOddsBatchSize = 250` rows and run each batch in its own
`TxNamed(ctx, "upsert_odds", ...)` call. When `s.tx != nil`, keep running inside the caller's existing transaction so
callers that require atomicity across tables stay atomic. Return `changed = true` if any batch modified rows.

In `internal/refresh`, keep upstream HTTP fetches concurrent in `runBoundedSources`, but gate background DB write
transactions in `Service` with a lightweight `writeMu sync.Mutex` helper (`s.withWriteLock(ctx, fn)` that respects
`ctx.Done()` before acquiring via a 1-buffered semaphore channel `writeSem chan struct{}` initialized to capacity 1).
Because `writeSem` is acquired only around the short `TxNamed` write phase (after the HTTP fetch and JSON parsing
finish), upstream fetches remain parallel while SQLite writer lock queueing and `SQLITE_BUSY` / deadline failures
disappear, and foreground web writes can slip in between short chunks.

```mermaid
sequenceDiagram
  participant W as Refresh Worker (1..N)
  participant HTTP as ESPN / Odds API
  participant Gate as refresh.writeSem (cap 1)
  participant DB as SQLite Writer (MaxOpenConns=1)

  par Concurrent upstream fetches
    W->>HTTP: Fetch roster / summary / odds
    HTTP-->>W: Parsed payload
  end
  W->>Gate: Acquire (select on ctx.Done)
  Gate-->>W: Acquired
  loop Up to 250 rows per batch (UpsertOdds)
    W->>DB: TxNamed(ctx, op, ...)
    DB-->>W: Commit (<100ms), log wait_ms + exec_ms if slow
  end
  W->>Gate: Release
```

### 2. Week-scoped `oddsCache` invalidation

Replace `txOddsDirty *atomic.Bool` on `Store` with a small `txOddsInvalidation` struct allocated per top-level
transaction:

```go
type txOddsInvalidation struct {
    mu      sync.Mutex
    all     bool
    weekIDs map[int64]struct{}
}
```

- `Store.markOddsWeeksDirty(weekIDs ...int64)` adds specific week IDs; `Store.markOddsAllDirty()` sets `all = true`.
- `oddsCache` keeps a global monotonic `version atomic.Uint64` (preserving `Store.OddsVersion()`), a
  `globalEpoch uint64`, and per-week entries `byWeek map[int64]cachedWeekOdds` with per-week `weekVer map[int64]uint64`:
  - `get(weekID)` returns `(rows, token, true)` where `token` captures `(globalEpoch, weekVer[weekID])`.
  - `set(weekID, token, rows)` stores only if both `globalEpoch` and `weekVer[weekID]` still match `token`.
  - `invalidateWeeks(weekIDs)` increments `version`, increments `weekVer[w]` and deletes `byWeek[w]` for each `w` in
    `weekIDs`. Other weeks stay warm.
  - `invalidateAll()` increments `version`, increments `globalEpoch`, and clears `byWeek`.
- `UpsertOdds` resolves distinct `game_id`s in the committed batch to their `week_id`s via
  `SELECT DISTINCT week_id FROM games WHERE id IN (...)` inside the transaction and calls
  `tx.markOddsWeeksDirty(weekIDs...)` (falling back to `markOddsAllDirty()` if no matching game rows exist).
  `SaveManualPlayerMatch` (`players.go`) and game deletion (`games.go`) call `tx.markOddsAllDirty()`.

### 3. Non-blocking on-demand game props (`GET /games/{id}/props`)

Add `KickGameProps(ctx context.Context, gameID string)` on `refresh.Service` (and the `Refresher` interface in
`internal/web`) using the existing `kickAsync` + singleflight machinery:

- Calls `s.SyncGameProps(runCtx, gameID)` in the background.
- On success (whether props changed or were already fresh), ensures `s.publishWeek(runCtx, game.WeekID)` fires SSE
  `board-updated` so connected pick boards refresh automatically.
- Respects `Shutdown` drain via `kickAsync` and singleflight deduplicates rapid double-taps on the same game.

Update `gameHandlers.props` (`internal/web/games.go`) and the "Load them" triggers in `web/templates/partials.html`:

- **When `?slip=<id>` is set:** Validate the game, kick `h.deps.Refresh.KickGameProps(r.Context(), gameID)` without
  blocking, and return `200 OK` with a small HTML status fragment
  (`<span class="inline-flex items-center gap-1.5 text-xs text-ink-muted" role="status" aria-live="polite">Loading props&hellip;</span>`)
  swapped into the button (`hx-swap="outerHTML"`). Do not emit `Hx-Trigger: board-updated` synchronously (that caused an
  immediate redundant `/pick/results` round trip before props arrived). When the background sync finishes, SSE
  `board-updated` triggers `#pick-slate` / `#pick-detail` to refresh with the new props.
- **When `?slip=` is omitted (standalone partial):** Kick `KickGameProps` in the background if `Refresh != nil`,
  immediately query cached `OddsForGame` + roster and render the `game-props` partial (showing cached props if present,
  or an inline "Loading props…" notice when empty).
- Update `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md` in the same task to
  document the async kickoff + SSE refresh behavior.

```mermaid
sequenceDiagram
  participant User as Phone (Pick Board)
  participant Handler as GET /games/{id}/props?slip={s}
  participant Refresh as refresh.KickGameProps (singleflight)
  participant SSE as SSE Hub (board-updated)

  User->>Handler: Tap "Load them"
  Handler->>Refresh: KickGameProps(ctx, gameID)
  Handler-->>User: 200 OK (~20ms) "Loading props..." (hx-swap="outerHTML")
  Refresh->>Refresh: SyncGameProps (Parlay API + chunked UpsertOdds)
  Refresh->>SSE: publishWeek(weekID) -> board-updated
  SSE-->>User: board-updated triggers #pick-slate / #pick-detail refresh
```

### 4. Complete server phase timing

Instrument the three handlers whose work currently lands in `other`:

- `internal/web/slips.go` (`highlights`): wrap `loadSlip` + `SlipMembers` + `LegsForSlip` + `GamesForWeek` (and any
  highlight query work) in `AddDBTiming`, keep `AddBoardTiming` around board/highlight scoring, and render via
  context-aware `renderPartialCtx(r.Context(), w, "highlights-strip", ...)` so `AddRenderTiming` records template time.
- `internal/web/pick.go` (`pickDock`): wrap `pickDockData` DB reads inside `AddDBTiming` (or record `AddDBTiming` inside
  `pickDockData` itself and remove the outer wrapper in `pickPageData` so there is no double-counting) and render via
  `renderPartialCtx`.
- `internal/web/games.go` (`props`): wrap `GameByID`, `OddsForGame`, `SlipsForWeek`, and `RosterForTeams` in
  `AddDBTiming`, wrap `board.BuildDualBook` in `AddBoardTiming`, and render via `renderPartialCtx`.

Ensure `renderPartialCtx` (or a context parameter on `renderPartial` where needed) calls
`AddRenderTiming(ctx, time.Since(start))` consistently with the existing `renderPage` / `renderPartial` helpers in
`internal/web/slips.go`.

### 5. Immediate HTMX tap feedback & stable-height loading states

Keep browser paint fast (~55ms) while making the ~300–500ms mobile RTT + server wait feel responsive:

- **CSS utilities (`web/tailwind/input.css`, compiled via `go generate ./...` to `web/static/app.css`):** Add
  lightweight `.htmx-request` / `.ui-tap-pending` rules using existing semantic tokens:
  - Active/pressed tap feedback on HTMX links and buttons (`active:scale-[0.98]` / opacity transition).
  - Subtle opacity/shimmer overlay on `#pick-body`, `#pick-detail`, and `#pick-slate` while `.htmx-request` is active on
    the target container, preserving current element height so there is zero layout jump.
- **Templates (`web/templates/partials.html`):**
  - Wire `hx-indicator="#pick-body"` on the `/slips/{id}/pick/results` search form and filter controls so typing or
    tapping a filter dims/shimmers the results container immediately.
  - Wire `hx-indicator="#pick-detail"` on `/slips/{id}/pick/detail` market tabs, game-slate links, and mobile detail
    search form so switching markets or games gives immediate visual feedback.
  - Update the two "Load them" buttons (`hx-get="/games/{{.ID}}/props?slip={{.SlipID}}"`) from `hx-swap="none"` to
    `hx-swap="outerHTML"` with `hx-disabled-elt="this"` so double-taps are prevented and the button immediately becomes
    the "Loading props…" status pill.

## Verification

- Standard checks:
  `go generate ./... && golangci-lint run ./... && go test -race ./... && python3 -m unittest scripts/weekly_stats_test.py`
- **SQLite contention & attribution (`internal/db`, `internal/refresh`):**
  - Unit test `TxNamed` logs `op`, `wait_ms`, and `exec_ms` when slow, and verify `wait_ms` captures lock-wait time
    while `exec_ms` captures body+commit time.
  - Unit test `UpsertOdds` with >500 rows splits into multiple batches, returns `changed=true` on inserts/updates and
    `changed=false` on identical re-upserts, and stays atomic when called inside an outer `Tx`.
  - Race test concurrent background refresh workers (`roster`, `summary`, `odds`) alongside concurrent foreground
    reads/writes to verify zero `SQLITE_BUSY` or deadline errors.
- **Week-scoped `oddsCache` (`internal/db`):**
  - Populate `OddsForWeek` for week A and week B; run `UpsertOdds` for a game in week A; assert week A reloads from
    SQLite while week B stays cached (zero SQLite query or preserved cached snapshot), and `OddsVersion()` increments.
  - Run `SaveManualPlayerMatch` and game deletion; assert both weeks are invalidated.
- **Async game props (`internal/refresh`, `internal/web`):**
  - `GET /games/{id}/props?slip=<id>` returns 200 immediately without waiting on a slow mock `SyncGameProps`, renders
    the "Loading props…" status fragment, does not send `Hx-Trigger: board-updated` synchronously, and publishes
    `board-updated` on the SSE hub once the background sync finishes.
  - `GET /games/{id}/props` (no `?slip=`) returns cached props immediately and triggers background refresh without
    blocking.
  - Rapid duplicate taps coalesce via singleflight into one upstream fetch.
- **Phase timing (`internal/web`):**
  - Handler tests for `GET /slips/{id}/highlights`, `GET /slips/{id}/pick/dock`, and `GET /games/{id}/props` attach
    `WithPhaseTimings` and assert `DB() > 0` and `Render() > 0` (and no double-counting on `pickBoard`).
- **HTMX tap feedback (`internal/web`, `web/templates`):**
  - Template tests assert `hx-indicator="#pick-body"` on pick results controls, `hx-indicator="#pick-detail"` on pick
    detail tabs/search, and `hx-swap="outerHTML"` + `hx-disabled-elt="this"` on "Load them" buttons.

## Risks

- **Chunked `UpsertOdds` partial visibility:** Splitting a large `UpsertOdds` into 250-row transactions means a
  concurrent reader between batches sees a mix of old and new `fetched_at` timestamps for one game. Mitigation:
  `CurrentOdds` already filters to the newest `fetched_at` per `(game_id, is_prop)` group, and all rows in one sync
  share the same `FetchedAt` timestamp—so keep all rows for a single `(game_id, is_prop)` together or use one shared
  `FetchedAt` and invalidate `oddsCache` after each batch; even better, group chunks by `game_id` where a single game's
  props fit in a batch, and only call `publishWeek` after all batches finish.
- **SSE disconnected during async prop load:** If a user's SSE stream is closed when they tap "Load them",
  `board-updated` won't reach them automatically. Mitigation: `app.js` reconnects SSE on user interaction/visibility,
  and tapping the game or refreshing reloads cached props; document this in the loading state copy and verify SSE
  reconnect behavior stays intact.
- **Double-counting `db_ms` in `pickPageData`:** Moving `AddDBTiming` into `pickDockData` could double-count if
  `pickPageData` also wraps `pickDockData`. Mitigation: remove the outer `dockStart` timing wrapper in `pickPageData`
  when instrumenting `pickDockData` directly, and assert exact phase accounting in tests.
- **Cache staleness if a new odds-mutating query forgets invalidation:** Mitigation: keep `markOddsAllDirty()` as the
  safe default for any mutation that does not pass explicit `weekID`s, and cover `UpsertOdds`, `SaveManualPlayerMatch`,
  and game deletion in `odds_test.go`.

## TODO

### Phase 1: SQLite transaction attribution, write contention relief, and week-scoped odds cache

Complexity: medium (coordinates SQLite transaction primitives, per-week cache epoch/versioning across committed writes,
and background refresh write serialization without breaking WAL or single-writer invariants)

Risk: medium (touches core SQLite write paths and odds cache invalidation; unit and `-race` tests verify correctness
well, while production refresh bursts confirm real-world stall reduction)

- [x] Add `Store.TxNamed` in `internal/db/store.go` splitting `wait_ms` (`BeginTx`) and `exec_ms` (`fn` + `Commit`) in
      `slow sqlite tx` logs, label `internal/db` and `internal/refresh` transaction callers, and chunk standalone
      `Store.UpsertOdds` calls into 250-row batches with unit tests covering batching, outer-tx atomicity, and slow-tx
      log fields.
- [x] Add a context-aware write gate (`writeSem` of capacity 1) in `internal/refresh` around background DB write
      transactions so concurrent ESPN/odds workers fetch HTTP in parallel but serialize SQLite writes, with a `-race`
      stress test verifying concurrent refreshes and foreground reads succeed without `SQLITE_BUSY` or deadline errors.
- [x] Replace global `txOddsDirty` invalidation with week-scoped `oddsCache` invalidation (`invalidateWeeks` for
      `UpsertOdds` via `game_id -> week_id` lookup, `invalidateAll` fallback for `SaveManualPlayerMatch` and game
      deletion) while preserving `Store.OddsVersion()`, with unit tests proving week A writes leave week B cached.

### Phase 2: Non-blocking on-demand game props

Complexity: medium (coordinates singleflight async prop kickoff, SSE `board-updated` publication, both `?slip=` and
standalone prop handler responses, and living doc updates)

Risk: medium (changes user-facing prop-loading HTTP and HTMX swap contracts; handler and refresh tests cover the flow,
while real-device SSE delivery confirms end-to-end UX)

- [x] Add `KickGameProps(ctx, gameID)` on `refresh.Service` (and the web `Refresher` interface) using `kickAsync` +
      singleflight so on-demand prop syncs run in the background, drain cleanly on shutdown, and publish SSE
      `board-updated` for the game's week upon completion, with unit tests covering deduplication and SSE publication.
- [x] Update `GET /games/{id}/props` in `internal/web/games.go` and the "Load them" triggers in
      `web/templates/partials.html` to call `KickGameProps` without blocking: return an immediate "Loading props…"
      status fragment (`hx-swap="outerHTML"`, `hx-disabled-elt="this"`) when `?slip=` is set, and return cached props
      immediately when standalone; update `docs/reference/routes.md`, `docs/concepts/slips.md`, and
      `docs/concepts/data-refresh.md` to reflect the async flow, with handler and template tests.

### Phase 3: Complete server phase timing on hot partials

Complexity: low (pattern-following instrumentation using existing `AddDBTiming`, `AddBoardTiming`, and context-aware
render timing helpers across three handlers)

Risk: low (additive observability only; unit tests verify phase durations and prevent double-counting with no behavior
change)

- [x] Instrument `highlights` (`internal/web/slips.go`), `pickDock` / `pickDockData` (`internal/web/pick.go`, removing
      any duplicate outer timing in `pickPageData`), and `games.props` (`internal/web/games.go`) with `AddDBTiming`,
      `AddBoardTiming`, and context-aware `AddRenderTiming`, and add handler tests verifying non-zero `DB()` and
      `Render()` phase timings.

### Phase 4: Immediate HTMX tap feedback and stable-height loading states

Complexity: low (local template and Tailwind CSS additions using built-in HTMX `htmx-request` / `hx-indicator` classes
and existing semantic design tokens)

Risk: low (visual feedback only with no server API changes; template tests verify indicator wiring and
`go generate ./...` regenerates `app.css`)

- [x] Add `.htmx-request` loading-state styles (subtle shimmer/opacity preserving container height and active tap press
      feedback) in `web/tailwind/input.css`, regenerate `web/static/app.css` via `go generate ./...`, wire
      `hx-indicator="#pick-body"` on `/pick/results` controls and `hx-indicator="#pick-detail"` on `/pick/detail`
      tabs/search in `web/templates/partials.html`, and add template assertions in `internal/web/pick_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
