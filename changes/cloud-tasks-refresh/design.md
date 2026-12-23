# Design: Run background refreshes via on-demand Cloud Tasks

## Key decisions

- **Approach:** Extract the existing zero-dependency Cloud Tasks REST client from `internal/reminders` into a shared
  `internal/cloudtasks` package, add a synchronous `RunKick(ctx)` pass on `internal/refresh.Service` served by a
  fail-closed `POST /internal/refresh` endpoint, and have `kickOnPage` enqueue a deduplicated Cloud Task (gated by a
  60-second in-memory cooldown and a 60-second task-name bucket) while the page request is still active. Keep in-process
  `Kick()` as the fallback in local dev, sandbox mode, tests, and whenever Cloud Tasks enqueue fails or config is unset.
  Alongside that, raise SQLite's `busy_timeout` from 5s to 30s and move `singleflight` failure logging/backoff inside
  the shared callback.
- **Touches:** `internal/db` (pragmas), `internal/refresh` (`RunKick`, `singleflight` logging), `internal/cloudtasks`
  (new shared client extracted from `internal/reminders`), `internal/reminders` (delegate to `internal/cloudtasks`),
  `internal/config` (`REFRESH_TOKEN`, `REFRESH_QUEUE`), `cmd/server` (`POST /internal/refresh`, `kickOnPage`
  dispatcher), `deploy/` (`setup.sh`, `preflight.sh`, `deploy.sh`), and docs (`ARCHITECTURE.md`, `AGENTS.md`,
  `docs/concepts/data-refresh.md`, `docs/reference/config.md`, `docs/reference/routes.md`). Paid odds credit floors,
  pick-time syncs, live SSE streams, slip-lock export enrichment, and the `Parlay Club — Refresh failures` alert policy
  must not change.
- **Done when:** A cold-start `GET /` on Cloud Run with request-based billing enqueues one Cloud Task to
  `POST /internal/refresh`, the sync (including `nflverse` and game-day pre-fill) finishes at unthrottled CPU without
  `context deadline exceeded` or `SQLITE_BUSY` errors, repeated page loads within 60 seconds emit zero duplicate tasks,
  and a failing `singleflight` source logs `"refresh failed"` once per flight.

## Context

Today, `cmd/server` wires `kickOnPage(refresher.Kick)` around authenticated app routes. `Kick()` spawns a detached
goroutine (`context.WithoutCancel`) that runs `kick(ctx)`: scoreboard sync, settled-week pruning, either
`maybeRunGameDayPrefill` or `freeSourcesFor` via the three-lane scheduler (`laneFast`, `laneWeather`, `laneBulk`), an
async `triggerEvalSnapshot` goroutine, and `notifyAfterPass` (reminder sync).

On Cloud Run with request-based CPU allocation, `GET /` completes in 7–14 ms and leaves no active HTTP request. Once
startup CPU boost ends, the container is throttled to 100 ms CFS quota slices. Meanwhile, `deploy/entrypoint.sh`
restores `/data/parlay.db` without a local WAL on every cold start, so Litestream immediately takes a full ~60 MB L0
snapshot in a separate process. `internal/db.Store` serializes in-process writes through `writeSem`, but cannot see
Litestream's cross-process lock; with `busy_timeout(5000)`, writes fail with `SQLITE_BUSY` or queue past `syncTimeout`
(30s) / `bulkSyncTimeout` (90s).

`internal/reminders/cloud_tasks.go` already implements a lightweight Cloud Tasks REST client using the GCE metadata
server token cache (`metadataTokenCache`), deterministic hashed task names (treating HTTP 409 as `ErrAlreadyExists`),
and `POST /internal/reminders` bearer-token auth outside CSRF middleware. `deploy/setup.sh` already provisions the Cloud
Tasks queue and grants `parlay-runtime` `roles/cloudtasks.enqueuer`.

### Before

```mermaid
flowchart LR
  GET["GET / (7-14 ms)"] --> KOP["kickOnPage"]
  KOP -->|"detached goroutine"| KICK["refresh.Service.kick"]
  KICK -->|"CPU throttled after GET returns"| LANES["laneFast / laneWeather / laneBulk"]
  KICK -->|"detached goroutine"| EVAL["refreshEvalSnapshot"]
  LANES -->|"writeSem + 5s busy_timeout"| DB[("SQLite")]
  LS["Litestream L0 snapshot"] -->|"cross-process lock"| DB
```

## Approach

### Shared Cloud Tasks client (`internal/cloudtasks`)

Extract the generic Cloud Tasks REST client from `internal/reminders/cloud_tasks.go` into `internal/cloudtasks`:

- `Client` holds `queue`, `tasksURL`, `*http.Client`, and `*metadataTokenCache`.
- `TaskSpec` carries `Key` (used to build the deterministic 4-hex-FNV-prefixed task name), `URL`, `BearerToken`,
  optional `ScheduleTime` (omitted for immediate dispatch), and optional `DispatchDeadline`.
- `Enqueue(ctx, TaskSpec)` posts to Cloud Tasks v2 `tasks.create`, returning `ErrAlreadyExists` on HTTP 409.
- `ValidQueuePath(queue)` validates `projects/{project}/locations/{region}/queues/{queue}`.

`internal/reminders.CloudTasks` becomes a thin wrapper around `cloudtasks.Client` that formats reminder task keys and
URLs, preserving its existing public API and tests.

### Synchronous `RunKick` and `POST /internal/refresh`

Add `RunKick(ctx context.Context) error` on `internal/refresh.Service`:

- Runs the same pass as `kick(ctx)` synchronously under `ctx` (linked to `s.stopCtx` via `context.AfterFunc` so shutdown
  still cancels in-flight work):
  1. `currentWeek` + scoreboard sync + `pruneSettledWeeks`.
  2. `maybeRunGameDayPrefill(ctx, games, now)` or `freeSourcesFor` + `runScheduledSources`.
  3. Synchronous eval snapshot refresh (`refreshEvalSnapshotSync(ctx, now)`, guarded by `s.evalRunning` and
     `EvalSnapshotSource` backoff so it still coalesces with any concurrent pass).
  4. `notifyAfterPass(ctx)` to sync reminder tasks.
- Returns an error only when the initial `currentWeek` store read fails (a transient DB error that Cloud Tasks may
  retry); individual source failures remain fail-soft, logged once and placed in 5-minute backoff just like `Kick()`.

Mount `POST /internal/refresh` on `outer` in `cmd/server/main.go` (outside cookie/CSRF middleware, matching
`POST /internal/prefill` and `POST /internal/reminders`):

- Fail-closed bearer auth against `REFRESH_TOKEN`: `404` when empty, `401` on missing/invalid bearer token, `503` in
  sandbox mode.
- Bounds execution with `refreshTaskTimeout = 3 * time.Minute` (linked to `stopCtx`) and calls `refresher.RunKick(ctx)`.
- Returns `200 OK` JSON (`{"status":"ok"}`) on completion, or `500` JSON on a fatal store error.

### Cooldown-gated dispatch from `kickOnPage`

In `cmd/server`, wrap the page-load kick callback in a `refreshDispatcher` when `cfg.IsProd() && !cfg.Sandbox` and both
`refreshQueue` (`REFRESH_QUEUE`, falling back to `REMINDER_QUEUE`) and `REFRESH_TOKEN` are set:

- Maintains `mu sync.Mutex` and `lastEnqueued time.Time` with `kickDispatchCooldown = 60 * time.Second`.
- On a full-page `GET`, `kickOnPage` starts dispatch **concurrently with `next.ServeHTTP(w, r)`** and waits for the
  enqueue before returning the response (bounded by a 2-second enqueue timeout), so:
  - Within 60 seconds of the last enqueue, dispatch returns immediately with zero I/O and zero added latency.
  - On cold start (or after 60 seconds), the Cloud Tasks HTTP POST overlaps with page rendering while CPU is 100%
    unthrottled, guaranteeing the task is durably queued before the response closes.
- Task key is `fmt.Sprintf("refresh-%d", now.UTC().Unix()/60)`, so concurrent instances or races in the same minute
  collapse via Cloud Tasks `409 Conflict` (`ErrAlreadyExists`).
- On any non-409 enqueue error, log a warning and fall back to `refresher.Kick()` in-process so refreshes still run.
- When `REFRESH_TOKEN` or `refreshQueue` is unset (local dev, sandbox, tests, or prod prior to secret setup),
  `kickOnPage` calls `refresher.Kick()` directly, unchanged.

### After

```mermaid
flowchart LR
  GET["GET / (~10 ms)"] --> KOP["kickOnPage"]
  KOP -->|"within 60s cooldown"| NOOP["No-op (0 ms)"]
  KOP -->|"cooldown elapsed (overlaps render)"| DISP["refreshDispatcher"]
  DISP -->|"enqueue refresh-{minute}"| CT["Cloud Tasks"]
  DISP -.->|"enqueue error / dev"| LOCAL["In-process Kick()"]
  CT -->|"POST /internal/refresh<br/>(unthrottled CPU)"| EP["newRefreshHandler"]
  EP --> RK["refresh.Service.RunKick"]
  RK --> LANES["laneFast / laneWeather / laneBulk + Eval"]
  LANES -->|"writeSem + 30s busy_timeout"| DB[("SQLite")]
  LS["Litestream L0 snapshot"] -->|"coexists without SQLITE_BUSY"| DB
```

```mermaid
sequenceDiagram
  participant User as Browser
  participant CR as Cloud Run (parlay-club)
  participant CT as Cloud Tasks
  participant DB as SQLite + Litestream

  User->>CR: GET / (cold start)
  Note over CR,DB: Litestream restores DB & starts L0 snapshot
  par Render page
    CR->>DB: Read home data
  and Enqueue refresh (if >60s since last)
    CR->>CT: tasks.create (name=refresh-{min}, POST /internal/refresh)
    CT-->>CR: 200 OK (or 409 already exists)
  end
  CR-->>User: 200 OK (HTML)
  CT->>CR: POST /internal/refresh (Bearer REFRESH_TOKEN)
  Note over CR: Full 1 vCPU allocated while request is open
  CR->>DB: RunKick (scoreboard, free sources / prefill, eval, reminders)
  CR-->>CT: 200 OK
  Note over CR: Instance idles on request-based billing until scale-to-zero
```

### SQLite `busy_timeout` and `singleflight` deduplication

- In `internal/db/db.go`, raise `busy_timeout(5000)` to `busy_timeout(30000)` in both `pragmas` and `readPragmas`.
  Individual write transactions remain bounded by their Go context deadlines (`requestTimeout = 10s`,
  `syncTimeout = 30s`, `bulkSyncTimeout = 90s`), so a stuck lock cannot hang forever, while Litestream's cold-start L0
  snapshot no longer trips `SQLITE_BUSY` at 5 seconds.
- In `internal/refresh/refresh.go`, move `"refresh failed"` logging, `s.backOff`, and `s.clearBackoff` inside the
  `s.flight.Do` callback in both `refreshSyncReport` and `runFlightEnrich` so N concurrent callers sharing one failed
  flight produce 1 log line and 1 backoff update.

### Trade-offs and rejected options

- **Instance-based billing (`--no-cpu-throttling`):** Rejected because ~400 monthly cold starts × 15-minute idle windows
  cost ~$7/month, whereas on-demand Cloud Tasks (~400 tasks/month) stay well within Cloud Tasks' 1M/month free tier.
- **Browser-fired `fetch('/internal/refresh')`:** Rejected because closing the tab after a quick score check aborts the
  request mid-sync and exposes refresh triggering to client lifecycles.
- **Separate dedicated Cloud Tasks queue vs reusing `REMINDER_QUEUE`:** Supporting `REFRESH_QUEUE` with fallback to
  `REMINDER_QUEUE` avoids extra GCP provisioning while keeping an override available if queue settings ever diverge.

## Verification

- Run standard suite, race detector, and linters: `go test -race ./... && golangci-lint run ./...` and
  `shellcheck deploy/*.sh`.
- **SQLite pragmas (`internal/db`):** Verify `Open` and `OpenReadOnly` / read pool report `busy_timeout = 30000`.
- **Single-flight logging (`internal/refresh`):** Launch 3 concurrent `refreshSyncReport` callers on a failing source
  and assert `"refresh failed"` is logged exactly once and backoff is recorded.
- **Cloud Tasks client (`internal/cloudtasks` & `internal/reminders`):** Verify metadata token caching, deterministic
  task naming, `ScheduleTime` omission for immediate tasks, `DispatchDeadline` serialization, `409` →
  `ErrAlreadyExists`, and existing reminder scheduler tests passing unchanged.
- **`POST /internal/refresh` & dispatcher (`cmd/server`):**
  - `404` when `REFRESH_TOKEN` is empty; `401` on missing/wrong bearer token; `503` in sandbox mode; `200` on `RunKick`
    completion; `500` on fatal store error.
  - `kickOnPage` enqueues once on cold start, skips enqueue within the 60s cooldown, handles `ErrAlreadyExists`
    silently, falls back to in-process `Kick()` when enqueue fails, and stays on in-process `Kick()` when unconfigured.
- **Production verification (post-deploy):** Set `refresh-token` secret (and `REMINDER_QUEUE` / `REFRESH_QUEUE` repo
  variable), trigger a cold-start `GET /`, and confirm Cloud Logging shows `POST /internal/refresh` completing at
  unthrottled CPU with zero `refresh failed` or `SQLITE_BUSY` entries.

## Risks

- **Added latency on cold-start `GET /` if Cloud Tasks API is slow:** Mitigated by running the enqueue concurrently with
  page rendering, capping it at a 2-second timeout, and short-circuiting all subsequent requests for 60 seconds via
  in-memory cooldown.
- **Silent misconfiguration (missing `REFRESH_TOKEN` or `REFRESH_QUEUE`):** Falls back cleanly to in-process `Kick()`,
  so refreshes never stop working, and `deploy/preflight.sh` prints a clear notice when `refresh-token` has no enabled
  version (matching `prefill-token` and `reminder-token`).
- **Cloud Tasks retry storm on `POST /internal/refresh`:** Mitigated by returning `200 OK` when individual upstream
  sources fail (they already enter 5-minute in-memory backoff) and returning `500` only on fatal store errors; the queue
  also caps retries at 3 attempts with 30s min backoff.
- **Duplicate `RunKick` + `POST /internal/prefill` concurrency:** Both share `refresh.Service`'s `singleflight` and
  `sync_state` idempotency windows, so overlapping calls coalesce without double-spending paid odds credits.

## TODO

### Phase 1: Raise SQLite busy timeout and deduplicate singleflight failure logs

Complexity: low (localized changes in two packages with clear existing patterns and no new interfaces)

Risk: low (small blast radius; unit tests directly assert pragma values and singleflight log counts)

- [x] Raise `busy_timeout` from `5000` to `30000` in `internal/db/db.go` (`pragmas` and `readPragmas`) and update the
  pragma assertions in `internal/db/db_test.go`.
- [x] Move `"refresh failed"` logging, `backOff`, and `clearBackoff` inside the `s.flight.Do` callback in
      `internal/refresh/refresh.go` (`refreshSyncReport` and `runFlightEnrich`), and add a concurrent-caller test
      verifying one error log per failed flight.

### Phase 2: Extract shared Cloud Tasks client

Complexity: low (mechanical extraction of the existing REST client and token cache from `internal/reminders` into
`internal/cloudtasks`)

Risk: low (pure refactor behind existing `reminders` tests covering token caching, task payloads, and 409 handling)

- [x] Create `internal/cloudtasks` with `Client`, `TaskSpec`, deterministic hashed task naming, `ValidQueuePath`,
      `ErrAlreadyExists`, and `metadataTokenCache`, along with unit tests for immediate and scheduled tasks, token
      reuse, and HTTP 409 / error handling.
- [x] Refactor `internal/reminders/cloud_tasks.go` to delegate to `internal/cloudtasks.Client` without changing reminder
  task names, URLs, or error messages, keeping all `internal/reminders` tests green.

### Phase 3: Add on-demand Cloud Tasks refresh dispatch and `/internal/refresh` endpoint

Complexity: medium (coordinates synchronous `RunKick`, config, bearer-authenticated `/internal/refresh`, cooldown-gated
Cloud Tasks dispatch with in-process fallback, deploy scripts, and architecture/concept docs)

Risk: medium (touches production refresh execution and an internal bearer endpoint; unit tests cover auth, cooldown,
deduplication, and fallback while real Cloud Tasks delivery and Cloud Run CPU allocation are verified in production)

- [x] Add `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go` running the full kick pass synchronously
      (including coalesced synchronous eval snapshot refresh and `notifyAfterPass`, cancelled on shutdown), with unit
      tests in `internal/refresh/`.
- [x] Add `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) to `internal/config`, mount
      `POST /internal/refresh` with fail-closed bearer auth in `cmd/server/main.go`, and wire a 60s-cooldown Cloud Tasks
      dispatcher into `kickOnPage` (overlapping page render with a 2s enqueue timeout, 60s task-name bucket, and
      in-process `Kick()` fallback on error or when unconfigured), with unit tests in `internal/config/` and
      `cmd/server/`.
- [x] Add `refresh-token` / `REFRESH_QUEUE` wiring to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh`,
  and update `ARCHITECTURE.md` (add background refresh Cloud Tasks boundary), `AGENTS.md`,
  `docs/concepts/data-refresh.md`, `docs/reference/config.md`, and `docs/reference/routes.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
