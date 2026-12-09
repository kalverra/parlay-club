# Design: Performance and GCP cost hardening

## Key decisions

- **Approach:** Remove redundant `OddsForWeek` scans by splitting `/activity` and `/share-card` off `slipPageData`,
  scoping `analyzer.LoadSlipSignals` to a slip's games, and adding an in-process `(weekID, oddsVersion)` cache on
  `db.Store` and the pick board rather than introducing Redis or a second service. Pair this with a 15-minute hard cap
  on non-live SSE streams, response gzip middleware, a static `Disallow: /` `/robots.txt`, `apiKey` redaction in odds
  transport errors, tuned Litestream sync/compaction intervals with `-integrity-check quick`, and a production
  `VACUUM` + region migration from `us-east4` to `us-east1`.
- **Touches:** `internal/web` (slip partials, pick board, gzip middleware, `/robots.txt`),
  `internal/analyzer/signals.go`, `internal/db` (`Store` odds cache and version counter), `internal/live/stream.go`,
  `internal/ingest/odds/client.go`, `cmd/server/main.go`, `deploy/` (`litestream.yml`, `entrypoint.sh`, `setup.sh`),
  living docs (`persistence.md`, `live-updates.md`, `routes.md`, `gcp-setup.md`, `deploy.md`), and live GCP resources in
  `us-east4` / `us-east1`. HTML templates, analyzer scoring, Hit chance, Price tag, Parlay grade, Construction linter,
  and paid API refresh cadences do not change.
- **Done when:** Slip partials (`/panel`, `/activity`, `/share-card`) and pick-board endpoints (`/pick/slate`,
  `/pick/detail`, `/pick/results`) serve under 100 ms p50 in prod, HTML responses carry `Content-Encoding: gzip`,
  `/robots.txt` returns `200` without auth, timed-out odds errors never contain `apiKey=`, non-live SSE streams close at
  or before 15 minutes, and prod serves from `us-east1` with a vacuumed SQLite file well under 150 MB and cold starts
  under 5 seconds.

## Context

The app runs as a single Go binary on Cloud Run (`maxScale: 1`, `1 vCPU`, `1 GiB` RAM, gen2) backed by one SQLite file
at `/data/parlay.db` in tmpfs, replicated to GCS by Litestream.

```mermaid
flowchart TD
  REQ["HTTP / HTMX requests"] --> MAIN["cmd/server/main.go<br/>public routes + middleware"]
  MAIN --> WEB["internal/web<br/>slips.go, pick.go, routes.go"]
  WEB -->|"panel, activity, share-card"| SPD["slipPageData()"]
  SPD --> SIG["internal/analyzer/signals.go<br/>LoadSlipSignals()"]
  SIG --> OFW["internal/db/odds.go<br/>Store.OddsForWeek() (17.9k rows)"]
  WEB -->|"pick/slate, detail, results"| OFW
  WEB -->|"GET /slips/{id}/events"| LIVE["internal/live/stream.go"]
  MAIN --> REFRESH["internal/refresh"]
  REFRESH --> ODDS["internal/ingest/odds/client.go"]
  OFW --> SQLITE[("/data/parlay.db (tmpfs)")]
  SQLITE <--> LS["Litestream (10s sync)<br/>deploy/litestream.yml"]
  LS <--> GCS[("GCS us-east4 (12.4 GiB)")]
```

Key constraints and invariants:

- **Single writer, single instance:** Every SQLite write goes through one `db.Store` in one Cloud Run container. An
  in-memory cache invalidated inside `Store.UpsertOdds` (after transaction commit) is strictly consistent across all
  handlers.
- **Read pool vs. transaction store:** `Store.Tx` creates a shallow `&Store{db, readDB, tx, logger}`
  ([store.go](file:///Users/adamhamrick/Projects/parlay-club/internal/db/store.go#L97)), and `Store.WithLogger` returns
  a shallow copy ([store.go](file:///Users/adamhamrick/Projects/parlay-club/internal/db/store.go#L56)). Any shared
  cache/version state on `Store` must live behind a pointer struct shared across `WithLogger` and `Tx` copies, and cache
  invalidation inside a transaction must wait until commit (or bump on commit) so uncommitted writes never poison cached
  reads.
- **SSE streaming and gzip:** `GET /slips/{id}/events` requires `http.Flusher` and unbuffered chunked writes. Any gzip
  middleware must skip `text/event-stream` (or `/events`) and preserve `http.Flusher` when wrapping writers.
- **Deploy and CI region wiring:** `deploy/setup.sh` and `.github/workflows/deploy.yml` already parameterize region via
  `REGION` / `GCP_REGION` and bucket via `LITESTREAM_BUCKET`, making `us-east1` migration clean once the bucket,
  Artifact Registry repo, and custom domain mapping exist in `us-east1`.

## Approach

### 1. Slim slip partials and scoped slip signals

Split `/slips/{id}/activity` and `/slips/{id}/share-card` off `slipPageData` in `internal/web/slips.go`:

- `activity(w, r)` loads only `Store.ActivityForSlip(ctx, slip.ID)` and maps rows into
  `SlipPage{Slip: &SlipView{ID: slip.ID, Activity: activity}}` for `slip-activity`.
- `shareCard(w, r)` loads only the fields `slip-share-card` (`slip-share-view`) renders (`SlipMembers`, `LegsForSlip`,
  `GamesForWeek`, `LoadSlipSignals`/`ReviewSlip`, `legMedia`, `slipSplitLinesForLegs`, `slipLiveGames`,
  `loadRecordGrades` when graded, and `payoutView`), skipping `ActivityForSlip`, `VotesForSlip`, `siblingSlips`,
  `EnsureSlipShareToken`, `lockedNextKickoff`, and `highlightsURL`. Because `slip-share-view` renders `slip-review` and
  leg review pills, `shareCard` still calls `LoadSlipSignals`, which stops calling `OddsForWeek` once Phase 1 Task 2
  scopes `LoadSlipSignals` to the slip's `games`.
- In `internal/analyzer/signals.go`, update `LoadSlipSignals` to load odds only for the distinct game IDs present in
  `games` (using `Store.OddsForGames(ctx, gameIDs)` or `Store.OddsForGame` when `len(games) < weekGames`) instead of
  calling `Store.OddsForWeek(ctx, weekID)` unconditionally.

```mermaid
sequenceDiagram
  participant B as Browser (HTMX)
  participant H as slipHandlers
  participant S as db.Store (odds cache)

  B->>H: GET /slips/{id}/activity
  H->>S: ActivityForSlip(slip.ID)
  S-->>H: ~2 ms (no odds scan)
  H-->>B: slip-activity HTML

  B->>H: GET /slips/{id}/share-card
  H->>S: Members + Legs + Games + Payout
  S-->>H: ~15 ms (no full-week odds scan)
  H-->>B: slip-share-card HTML

  B->>H: GET /slips/{id}/panel
  H->>S: LoadSlipSignals (cached odds)
  S-->>H: <30 ms
  H-->>B: slip-panel HTML
```

### 2. In-memory week odds cache and pick-board base cache

Add a pointer-backed `oddsCache` struct embedded in `db.Store`:

- Holds `mu sync.RWMutex`, `version atomic.Uint64`, and `byWeek map[int64]cachedWeekOdds` (storing `version uint64` and
  `rows []Odds`).
- `Store.OddsForWeek(ctx, weekID)`: when `s.tx == nil`, checks `byWeek[weekID]` under read lock; on hit, returns a
  shallow slice copy (or read-only slice documented not to be mutated) without touching SQLite. On miss, queries SQLite,
  stores under write lock (if version unchanged), and returns. When `s.tx != nil`, bypasses the cache so uncommitted
  writes remain visible inside the transaction.
- `Store.UpsertOdds` (and any other odds mutation helper): bumps `version` and clears `byWeek` after the write commits
  (using a post-commit hook or clearing in `Tx` after `tx.Commit()` succeeds, plus directly when `s.tx == nil`). Expose
  `Store.OddsVersion() uint64` so callers can key derived caches.
- In `internal/web/pick.go`, add a small in-memory `boardCache` on `slipHandlers` (or `web.Dependencies`) keyed by
  `(weekID, homeBook, oddsVersion)` caching the viewer-independent `board.BuildDualBook` base rows (or building with
  `mine = nil` and applying per-viewer `mine` flags cheaply in memory). This avoids re-running `BuildDualBook`
  (1.4–2.0s) on every `/pick/slate`, `/pick/detail`, and `/pick/results` request while keeping per-user picked badges
  exact.

### 3. SSE hard deadline, gzip middleware, `/robots.txt`, and `apiKey` redaction

- **SSE hard cap (`internal/live/stream.go`):** Add `maxIdleLifetime = 15 * time.Minute`. Alongside the sliding
  `idleDeadline` (3m) timer, non-live streams arm a `maxDeadline` timer (15m) that is never reset on events. When either
  expires, send `event: bye\ndata: {}\n\n` and return. Live streams keep their fixed `liveDeadline` (15m).
- **Gzip middleware (`cmd/server/main.go` or `internal/web/gzip.go`):** Wrap the HTTP handler with a lightweight
  `compress/gzip` middleware (level `gzip.BestSpeed`) that activates when `Accept-Encoding` contains `gzip` and skips
  `/events`, `text/event-stream`, `/static/` (or tiny responses under 1 KB), and already-encoded responses. Delegate
  `Flush()` on the wrapped `ResponseWriter` if needed, though skipping SSE routes avoids buffering altogether.
- **Static `/robots.txt` (`cmd/server/main.go`):** Register an unauthenticated `GET /robots.txt` handler alongside
  `/manifest.webmanifest` returning `200 OK`, `Content-Type: text/plain; charset=utf-8`,
  `Cache-Control: public, max-age=86400`, body `User-agent: *\nDisallow: /\n`.
- **Redact `apiKey` in odds errors (`internal/ingest/odds/client.go`):** Wrap transport errors from
  `c.httpClient.Do(req)` through a helper that strips or replaces `apiKey=<val>` on `*url.Error` (replacing `ue.URL`
  with `redactAPIKey(ue.URL)`) before returning `fmt.Errorf("get %s: %w", path, err)`.

### 4. Litestream tuning, default region `us-east1`, and production cutover

- **`deploy/litestream.yml`:** Raise `sync-interval` from `10s` to `30s` and L1 compaction from `5m` to `15m` (cutting
  GCS Class A `ListObjects`/`WriteObject` ops by ~3x).
- **`deploy/entrypoint.sh`:** Change `litestream restore` from `-integrity-check full` to `-integrity-check quick` to
  shave seconds off cold starts while still catching structural corruption.
- **`deploy/setup.sh`:** Change default `REGION` from `us-east4` to `us-east1`, and attach a 7-day GCS lifecycle rule or
  retention policy on the Litestream bucket if appropriate (verify it never deletes active Litestream LTX/snapshot
  files—Litestream manages its own LTX retention, so only apply lifecycle rules to `backups/` prefix if used).
- **Production cutover (Phase 6):**
  1. Restore a read-only local copy of `gs://parlay-club-parlay-litestream/parlay-recovered-20261130` and measure
     `page_count`, `freelist_count`, and `api_bodies` size by source key.
  2. Provision `us-east1` GCS bucket (`parlay-club-parlay-litestream-east1` or recreated bucket), Artifact Registry
     repo, and IAM bindings via `REGION=us-east1 deploy/setup.sh`.
  3. Maintenance window: drain `us-east4` Cloud Run service (`max-instances=0` or stop traffic), take a timestamped
     backup, run `VACUUM` (and prune old `api_responses` only if `api_bodies` exceeds 100 MB), verify
     `PRAGMA integrity_check` and row counts, seed the compacted DB into the `us-east1` Litestream replica, update
     GitHub vars (`GCP_REGION=us-east1`, `LITESTREAM_BUCKET`, `LITESTREAM_REPLICA_URL`), deploy to `us-east1`, move
     `parlay.hamricklabs.io` domain mapping to `us-east1`, verify `/readyz` and live flows, apply the Cloud Monitoring
     dashboard and alerts, then delete `us-east4` Cloud Run service, Artifact Registry repo, and dead `us-east4` GCS
     bucket/prefixes.

### 5. Free Cloud Monitoring dashboard, alerts, and weekly stats script

- **`deploy/monitoring/dashboard.json`:** Cloud Monitoring dashboard definition (applied via
  `gcloud monitoring dashboards create`) with six panels covering Cloud Run non-SSE request latency (p50/p95), startup
  latency (p95) and instance count, memory and CPU utilization (p95), daily billable instance time, 4xx/5xx counts, and
  GCS total bytes + Class A ops (`ListObjects`, `WriteObject`).
- **`deploy/monitoring/alerts.sh` (or JSON policies + `deploy/monitoring/apply.sh`):** Idempotent script using `gcloud`
  to create an email notification channel and configure four free alerts:
  1. Container memory utilization > 70% for 5 minutes.
  2. HTTP 5xx request count >= 3 in 5 minutes.
  3. Log-based metric on `message="refresh failed"` or `message="game-day prefill partial failure"` >= 1 in 15 minutes.
  4. Attach email notifications to the existing $5/month Cloud Billing budget (`notificationsRule` is currently empty).
- **`scripts/weekly-stats.py` + `mise.toml` task (`mise run stats`):** On-demand Python script (stdlib + `gcloud` access
  token, zero pip deps) that queries the last 7 days of Cloud Logging and Cloud Monitoring and prints a compact digest:
  top slow routes (p50/p95/max + response MB), 4xx/5xx counts, cold starts, `slow sqlite` counts, latest Litestream
  snapshot size and GCS bucket usage, paid Odds/Parlay API call counts, and estimated monthly GCP spend vs. free-tier
  limits.

## Verification

- Standard suite: `go test ./...`, `go test -short -race ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.
- **Slip partials:** Unit/handler tests confirm `/slips/{id}/activity` and `/slips/{id}/share-card` render identical
  HTML output as before without calling `OddsForWeek`.
- **Odds & board cache:** Unit tests + race detector confirm `OddsForWeek` hits the in-memory cache on repeated calls,
  returns fresh data immediately after `UpsertOdds` commits, bypasses cache inside an open `Tx` (and does not leak
  rolled-back writes), and `pick` handlers reflect newly added/removed user legs immediately while reusing cached base
  board rows.
- **SSE hard cap:** Fake-clock test in `internal/live/stream_test.go` sends periodic `slipUpdates`/`weekUpdates` every 2
  minutes on a non-live stream and asserts `ServeSlip` emits `event: bye` and exits at `maxIdleLifetime` (15m).
- **Gzip & `/robots.txt`:** Handler tests confirm HTML responses >= 1 KB return `Content-Encoding: gzip` with valid
  decompressed HTML when `Accept-Encoding: gzip` is sent, `/slips/{id}/events` is never gzipped and still flushes, and
  `GET /robots.txt` returns `200` with `Disallow: /` without a session cookie.
- **API key redaction:** Unit test in `internal/ingest/odds/client_test.go` triggers a canceled context / transport
  error and asserts `err.Error()` does not contain `testAPIKey`.
- **Monitoring & digest script:** Validate `deploy/monitoring/dashboard.json` is valid JSON matching the Cloud
  Monitoring dashboard schema, verify `scripts/weekly-stats.py` runs cleanly against live `gcloud` credentials (or
  fixture JSON in a unit check), and confirm all 4 alert policies and the billing budget notification channel are active
  after Phase 6.
- **Prod cutover verification:** Check `/readyz`, cold-start latency (<5s), p50 latency on
  `/panel`/`/activity`/`/pick/detail` (<100 ms), `parlay.db` snapshot size (<150 MB), and confirm `us-east4` resources
  are removed.

## Risks

- **Stale cache after odds write or rollback:** If a write path updates `odds` without bumping the cache version, or
  invalidates before commit while a concurrent reader repopulates stale rows, users see stale prices. *Mitigation:* Bump
  version + clear cache on commit in `Store.Tx` and in direct write methods; cover concurrent read/write and rollback
  with `-race` tests.
- **Missing fields on `/share-card`:** Trimming `slipPageData` could drop a field that `slip-share-card` renders (e.g.,
  share URL, leg badges, or payout). *Mitigation:* Audit every template reference in `slip-share-card` and add a
  golden/equivalence test comparing the trimmed handler output against `slipPageData`.
- **Gzip breaking SSE streaming:** Wrapping SSE responses in a gzip writer buffers frames and breaks live updates.
  *Mitigation:* Explicitly bypass gzip for `/events` and `text/event-stream` and verify with live SSE integration tests.
- **Data loss or extended downtime during `us-east1` cutover:** Running `VACUUM` or deleting `us-east4` prefixes before
  `us-east1` is verified could lose recent slips. *Mitigation:* Drain `us-east4` before snapshotting, keep a local + GCS
  backup until `us-east1` serves live traffic cleanly for at least 24 hours, then delete `us-east4`.

## TODO

### Phase 1: Slim slip partial handlers and scope slip signals

Complexity: medium (touches slip partial handlers, share-card template dependencies, and analyzer signal loading while
preserving exact rendered output)

Risk: medium (trimming `slipPageData` could drop a template field on `/share-card` or alter analyzer signals if a game
ID is missed, caught by handler and analyzer tests)

- [x] Refactor `activity` and `shareCard` in `internal/web/slips.go` to load only the data each template needs instead
      of calling `slipPageData`, with handler tests verifying rendered output equivalence and confirming `OddsForWeek`
      is not called.
- [x] Update `analyzer.LoadSlipSignals` in `internal/analyzer/signals.go` to load odds only for the slip's `games`
      instead of scanning the full week, with unit tests verifying identical `ReviewSlip` results on multi-game weeks.

### Phase 2: In-memory week odds and pick-board caching

Complexity: medium (coordinates shared pointer-backed cache state across `Store.WithLogger` and `Store.Tx` copies,
rollback-safe invalidation, and viewer-specific leg overlays on cached board rows)

Risk: medium (cache staleness or data races under concurrent HTMX requests and background refreshes, mitigated by
`-race` tests covering commit, rollback, and concurrent reads)

- [x] Add a thread-safe in-memory `OddsForWeek` cache and `OddsVersion()` counter to `internal/db/store.go` and
      `internal/db/odds.go` that invalidates on committed `UpsertOdds` writes and bypasses cache inside open
      transactions, with `-race` unit tests for hit, invalidation, and rollback.
- [x] Add an in-memory `(weekID, homeBook, oddsVersion)` base board cache in `internal/web/pick.go` that overlays
      per-viewer `mine` legs in memory across `pickPageData`, `pickSlateData`, and `pickResults`, with tests verifying
      cache reuse and immediate reflection of leg adds/deletes.

### Phase 3: Cap non-live SSE streams, gzip HTML, add `/robots.txt`, and redact API keys

Complexity: low (local, independent changes in four small modules with clear existing patterns and tests)

Risk: low (small blast radius and strong unit-test coverage; only SSE-vs-gzip interaction needs an explicit bypass test)

- [x] Add a 15-minute `maxIdleLifetime` hard cap on non-live streams in `internal/live/stream.go` with a fake-clock test
      in `internal/live/stream_test.go`, and update `docs/concepts/live-updates.md` to document the cap.
- [x] Add response gzip middleware (bypassing SSE) and an unauthenticated `GET /robots.txt` (`Disallow: /`) route in
      `cmd/server/main.go` with tests, and update `docs/reference/routes.md`.
- [x] Redact `apiKey` query values from `*url.Error` transport errors in `internal/ingest/odds/client.go` with a unit
      test in `internal/ingest/odds/client_test.go`.

### Phase 4: Tune Litestream and switch deployment defaults to `us-east1`

Complexity: low (straightforward config, entrypoint, setup script, and documentation updates)

Risk: medium (touches container boot restore command and deployment defaults, partially verified by local smoke tests
and `actionlint` rather than live GCP)

- [x] Update `deploy/litestream.yml` (`sync-interval: 30s`, L1 compaction `15m`) and `deploy/entrypoint.sh`
      (`-integrity-check quick`), and update `docs/concepts/persistence.md` to match.
- [x] Switch default `REGION` to `us-east1` in `deploy/setup.sh`, update `docs/guides/gcp-setup.md` and
      `docs/runbooks/deploy.md` for `us-east1`, and verify `actionlint` passes on `.github/`.

### Phase 5: Minimal free Cloud Monitoring dashboard, alerts, and weekly stats script

Complexity: low (self-contained JSON dashboard, gcloud alert apply script, and stdlib Python digest script with no Go
runtime changes)

Risk: low (read-only metrics/logging queries and additive GCP alert config; cannot affect live request serving)

- [x] Add `deploy/monitoring/dashboard.json` (6-panel Cloud Run + GCS dashboard) and `deploy/monitoring/apply.sh`
      (idempotent setup for the dashboard, email notification channel, memory >70%, 5xx >=3, refresh-failure log metric
      alert, and billing budget email), and link them from `docs/runbooks/deploy.md`.
- [x] Add `scripts/weekly-stats.py` (stdlib-only 7-day digest of slow routes, errors, cold starts, `slow sqlite` counts,
      Litestream snapshot/GCS size, paid API calls, and estimated monthly spend) and wire a `stats` task in `mise.toml`.

### Phase 6: Production DB vacuum, GCS cleanup, `us-east1` cutover, and alert activation

Complexity: medium (multi-step live infrastructure migration across GCS, Artifact Registry, Cloud Run, GitHub Actions
variables, Cloud Monitoring, and DNS/custom domain mapping)

Risk: high (live production maintenance window touching persistent SQLite state and GCS replicas where ordering mistakes
cause downtime or data loss; requires manual verification at each step)

- [x] Restore a read-only local copy of the live `parlay-recovered-20261130` replica, measure `page_count`,
      `freelist_count`, and `api_bodies` size per source key, and decide whether `VACUUM` alone brings `parlay.db` well
      under 150 MB or if old `api_responses` should also be pruned.
- [x] Provision `us-east1` infrastructure (GCS bucket, Artifact Registry repo, IAM bindings), drain `us-east4`, back up
      and `VACUUM` `parlay.db`, seed the `us-east1` Litestream replica, update GitHub vars (`GCP_REGION`,
      `LITESTREAM_BUCKET`, `LITESTREAM_REPLICA_URL`), deploy to `us-east1`, and cut over `parlay.hamricklabs.io`.
- [x] Run `deploy/monitoring/apply.sh` and `mise run stats` to activate the dashboard/alerts and verify `/readyz`,
      cold-start time, partial latencies, and snapshot size in `us-east1`, then delete the `us-east4` Cloud Run service,
      Artifact Registry repo, and legacy `us-east4` GCS bucket/prefixes once stable.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
