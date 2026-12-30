# Design: Compute the market-wide eval off the box

## Key decisions

- **Approach:** Compute the market-wide eval report off the box in the existing nightly backup workflow (and in the
  deploy workflow only when a new eval snapshot version has no object in GCS yet), store immutable timestamped JSON
  objects under `gs://$LITESTREAM_BUCKET/eval/market-eval-<version>/`, and read the latest version-matched object lazily
  in production with an in-memory cache and TTL revalidation. Drop the unused `eval_snapshots` and `eval_game_cache`
  SQLite tables and remove all production background eval-replay code and dead alerts. Ruled out: `pre-push` hooks with
  git-committed blobs (breaks offline/credential-less pushes and mutates after commit), baking into the Docker image
  (slows every deploy and ties freshness to deploys/drains), and keeping `eval_snapshots` in SQLite (dead rows and two
  competing storage systems).
- **Touches:** `internal/eval`, `cmd/eval`, `internal/web`, `web/templates/market_eval.html`, `internal/refresh`,
  `internal/config`, `cmd/server`, `internal/db` (migration `0050_drop_eval_cache_tables.sql` + dead-file removal),
  `internal/sandbox/reset.go`, `internal/prodclone/rewind.go`, `deploy/monitoring`, `.github/workflows/backup.yml`,
  `.github/workflows/deploy.yml`, `mise.toml`, and living docs (`docs/concepts/data-refresh.md`,
  `docs/concepts/docs-hub.md`, `docs/reference/schema.md`, `docs/reference/config.md`). Must not change: eval math,
  report contents, chart SVGs, Record Book replay cache, Cloud Run HTTP 429 alert, or single-instance/free-tier
  guardrails.
- **Done when:** Production serves `GET /docs/market-eval` from GCS with zero archive replays and zero background eval
  refresh work; `eval_snapshots` and `eval_game_cache` are dropped from SQLite; sandbox still renders
  `/docs/market-eval` from in-memory computation; `backup.yml` publishes a fresh versioned report nightly using existing
  `DEPLOY_SA` IAM; and `deploy.yml` seeds any missing new `SnapshotVersion` before draining Cloud Run.

## Context

Today, market-wide evaluation runs inside the single production Cloud Run instance (1 vCPU, 1 GiB RAM, 4 SQLite read
connections):

### Before

```mermaid
flowchart LR
  GET["Full-page GET"] --> KICK["refresh.Service<br/>Kick / RunKick"]
  KICK --> CACHE["eval.SnapshotCache<br/>RefreshIfStale (90s limit)"]
  CACHE --> PGC["LoadMarketSlateCached<br/>internal/eval/game_cache.go"]
  PGC <--> DB_PGC[("SQLite: eval_game_cache")]
  CACHE --> DB_SNAP[("SQLite: eval_snapshots")]
  WEB["GET /docs/market-eval<br/>internal/web/market_eval.go"] --> CACHE
  CACHE --> DB_SNAP
```

Key codebase constraints and seams:

- **`internal/lease/lease.go`** already implements a zero-dependency GCS JSON API client authenticated via the GCE/Cloud
  Run metadata server (`http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token`).
  Reusing the same metadata-token pattern keeps the binary free of the heavy GCP Go SDK.
- **`deploy/setup.sh`** grants `RUNTIME_SA` `roles/storage.objectAdmin` on `gs://$BUCKET`, and grants `DEPLOY_SA`
  `roles/storage.bucketViewer`, `roles/storage.objectViewer`, and `roles/storage.objectCreator`. Because `objectCreator`
  allows creating new objects (`storage.objects.create`) but not overwriting existing ones (`storage.objects.delete`),
  publishing immutable timestamped objects under a version prefix works with zero GCP IAM changes.
- **`internal/db`** currently maintains two tables solely for market-wide eval caching: `eval_snapshots`
  (`0030_eval_snapshots.sql`) and `eval_game_cache` (`0039_eval_game_cache.sql`). Both are cleared in
  `internal/sandbox/reset.go` and `internal/prodclone/rewind.go`. Neither is read by the Record Book
  (`internal/replay`).
- **`cmd/server/sandbox.go`** populates `evalCache` during bootstrap and reset so `/docs/market-eval` works offline with
  the small seeded Sunday history. **`cmd/server/clone.go`** has no refresher and already deletes `eval_snapshots`
  during rewind.
- **`deploy/monitoring`** tracks `parlay_eval_snapshot_failures` (metric, policy, and dashboard tile) alongside the
  Cloud Run HTTP 429 alert. Once production stops running eval refreshes, the failure metric and policy become dead.

## Approach

### After

```mermaid
flowchart LR
  subgraph Offline["GitHub Actions (ubuntu-latest)"]
    BACKUP["backup.yml<br/>(nightly 03:17 ET / manual)"] --> RESTORE["verify_replica.sh<br/>restored SQLite"]
    DEPLOY["deploy.yml<br/>(only if version prefix empty)"] --> RESTORE
    RESTORE --> CLI["cmd/eval --format snapshot"]
    CLI -->|"create immutable object"| GCS[("gs://$LITESTREAM_BUCKET/<br/>eval/market-eval-vN/<ts>.json")]
  end

  subgraph Runtime["Cloud Run (1 vCPU, 1 GiB)"]
    WEB["GET /docs/market-eval"] --> RC["eval.ReportCache<br/>(in-memory + 15m TTL + singleflight)"]
    RC -->|"lazy list + GET on miss/new name"| GCS
    REFRESH["refresh.Service<br/>(no eval refresh)"] -.-> SQLITE[("SQLite<br/>eval cache tables dropped")]
  end

  subgraph Local["Local dev / Sandbox / Clone"]
    SBX["sandboxRuntime"] -->|"ComputeInMemory"| RC_SBX["eval.ReportCache"]
    DEV["EVAL_REPORT_FILE (optional)"] -->|"FileReportSource"| RC_DEV["eval.ReportCache"]
  end
```

### 1. Snapshot artifact format and `cmd/eval`

Add a versioned envelope in `internal/eval` so the offline CLI and runtime reader share one JSON contract:

```go
// SnapshotPayload is the serialized artifact written by cmd/eval and read by
// ReportCache from GCS or a local file.
type SnapshotPayload struct {
    Version    string    `json:"version"`
    ComputedAt time.Time `json:"computed_at"`
    Report     Report    `json:"report"`
}
```

`cmd/eval` gains:

- `--format snapshot`: computes the full market-wide `Report` using `LoadMarketSlate` + `EvaluateSlateWithOptions`,
  wraps it in `SnapshotPayload{Version: eval.SnapshotVersion, ComputedAt: time.Now().UTC(), Report: report}`, and writes
  compact JSON (to stdout or `--out <path>`).
- `--print-version`: prints `eval.SnapshotVersion` and exits 0, so GitHub Actions workflows never hardcode `"v2"` in
  YAML.

### 2. GCS object layout and lazy reader (`internal/eval`)

Objects live at:

```text
gs://<bucket>/eval/market-eval-<SnapshotVersion>/<YYYYMMDDTHHMMSSZ>.json
```

Why immutable timestamped objects under a version prefix:

- `DEPLOY_SA` already has `roles/storage.objectCreator` + `roles/storage.objectViewer` — creating new timestamped
  objects requires zero IAM changes on existing GCP projects.
- Lexicographical ordering matches chronological ordering: listing `prefix=eval/market-eval-<version>/` with
  `fields=items(name)` returns a tiny response whose last item is the newest report.
- Old and new Cloud Run revisions with different `SnapshotVersion` values read separate prefixes and never collide
  during rollouts or rollbacks.
- The object name itself is the cache validator: on TTL expiry, if the latest object name matches the cached name, the
  reader skips downloading the ~146 KB body.

```mermaid
sequenceDiagram
  participant H as GET /docs/market-eval
  participant C as eval.ReportCache
  participant G as GCS JSON API

  H->>C: Get(ctx)
  alt fresh in memory (age < 15m)
    C-->>H: cached *Snapshot (0ms)
  else cold or TTL expired (singleflight)
    C->>G: GET /storage/v1/b/{bucket}/o?prefix=eval/market-eval-vN/&fields=items(name)
    alt newest name == cached name
      C-->>H: refresh checkedAt, return cached *Snapshot
    else newer object found
      C->>G: GET /storage/v1/b/{bucket}/o/{name}?alt=media
      C-->>H: decode, verify Version, swap cache, return *Snapshot
    else prefix empty or 404
      C-->>H: return (nil, false, nil)
    else transient GCS error
      C-->>H: log warn, keep stale cached *Snapshot if present
    end
  end
```

`ReportCache` replaces `SnapshotCache` for all callers:

- `NewReportCache(source ReportSource, opts ...ReportCacheOption)` where `ReportSource` is a small interface:
  `Load(ctx context.Context, currentKey string) (snap *Snapshot, key string, unchanged bool, err error)`.
- Three concrete sources:
  1. **`GCSReportSource`**: uses the same metadata-server bearer token transport pattern as `internal/lease` (with
     injectable `baseURL` and `*http.Client` for `httptest`), 5-second request timeout, prefix list + conditional media
     download, and `SnapshotVersion` verification.
  2. **`FileReportSource`**: reads a local `SnapshotPayload` JSON file (keyed by modtime+size) for local dev/clone
     inspection via optional `EVAL_REPORT_FILE`.
  3. **In-memory mode (`ComputeInMemory`)**: used by `sandboxRuntime` on bootstrap and reset to run `LoadMarketSlate` +
     `EvaluateSlateWithContext` over the small seeded sandbox database and store the resulting `*Snapshot` directly in
     `ReportCache` with no SQLite tables.

### 3. Production wiring, UI copy, and refresh removal

- **`cmd/server/main.go`**:
  - In production (non-offline), derive the bucket from `LITESTREAM_REPLICA_URL` (via `lease.ParseGCSReplicaURL`) or
    `LITESTREAM_BUCKET`, matching the existing lease helper, and wire
    `eval.NewReportCache(eval.NewGCSReportSource(...))`.
  - In dev/clone when `EVAL_REPORT_FILE` is set (added as an optional non-prod config field in `internal/config`), wire
    `eval.FileReportSource`. Otherwise wire an empty `ReportCache` (renders the empty/unavailable state).
  - In sandbox (`cmd/server/sandbox.go`), wire an empty `ReportCache` and call
    `r.evalCache.ComputeInMemory(ctx, r.store, state.Now)` in `rebuildMorning`.
- **`internal/refresh`**:
  - Remove `EvalSnapshotSource`, `Config.EvalCache`, `Service.evalCache`, `hasEvalRefresher`,
    `maybeRefreshEvalSnapshot*`, `refreshEvalSnapshot`, and the `nflverse`-deferral branch in `RunKick`.
  - Delete `internal/refresh/eval_snapshot_test.go`.
- **`internal/web/market_eval.go` & `web/templates/market_eval.html`**:
  - `marketEval` calls `h.deps.EvalCache.Get(r.Context())` (no `*db.Store` parameter).
  - Replace the `data-market-eval-warming` card ("Snapshot is building in the background") with a plain unavailable
    state (`data-market-eval-unavailable`: "Market-wide report is not published yet — reports are computed nightly from
    archived final games").
  - Update the coverage timestamp line from `Updated {{.ComputedAt}}` to `Computed {{.ComputedAt}} · refreshed nightly`
    so the page never implies live updates.

### 4. Database, storage, and monitoring cleanup

- **SQLite migration `internal/db/migrations/0050_drop_eval_cache_tables.sql`**:

  ```sql
  DROP TABLE IF EXISTS eval_game_cache;
  DROP TABLE IF EXISTS eval_snapshots;
  ```

  Dropping both tables lets SQLite reuse freed pages and shrinks subsequent Litestream L0 snapshots without needing an
  in-transaction `VACUUM` (which SQLite forbids inside migration transactions).

- **Delete dead code**:
  - `internal/db/eval_game_cache.go`, `internal/db/eval_game_cache_test.go`
  - `internal/db/eval_snapshots.go`, `internal/db/eval_snapshots_test.go`
  - `internal/eval/game_cache.go`, `internal/eval/game_cache_test.go`
  - Remove `eval_game_cache` and `eval_snapshots` from `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, and
    `internal/prodclone/rewind.go`.

- **Monitoring cleanup (`deploy/monitoring`)**:
  - Remove `metrics/eval-snapshot-failures.json` and `policies/eval-snapshot-failures.json`.
  - Remove the eval-snapshot-failures tile from `dashboard.json` and its test assertions in `monitoring_test.go` and
    `definitions_test.go`. Keep the Cloud Run HTTP 429 metric and alert intact.

### 5. Workflow publishing (`backup.yml`, `deploy.yml`) and local task

- **`.github/workflows/backup.yml`**:
  - After `Restore and verify the latest replica` produces `$BACKUP_FILE`:
    1. Set up Go (`actions/setup-go@v7.1.0` with `go-version-file: go.mod`).
    2. Resolve `version=$(go run ./cmd/eval --print-version)`.
    3. Compute `go run ./cmd/eval --db "$BACKUP_FILE" --format snapshot --out "$RUNNER_TEMP/market-eval.json"`.
    4. Upload
       `gcloud storage cp --quiet "$RUNNER_TEMP/market-eval.json" "gs://$BUCKET/eval/market-eval-${version}/$(date -u +%Y%m%dT%H%M%SZ).json"`.
    5. Log the uploaded object path in `$GITHUB_STEP_SUMMARY`.
- **`.github/workflows/deploy.yml`**:
  - Keep the restored replica path from `deploy/verify_replica.sh` (`$RUNNER_TEMP/replica.db`) in the pre-flight step.
  - Before `Build and push the image` (and before `Drain the old revision`):
    1. Set up Go and resolve `version=$(go run ./cmd/eval --print-version)`.
    2. Check `gcloud storage ls "gs://$BUCKET/eval/market-eval-${version}/" 2>/dev/null || true`.
    3. If non-empty (normal deploys), skip in ~1 second.
    4. If empty (new `SnapshotVersion` or first publish) and `$RUNNER_TEMP/replica.db` exists, run
       `cmd/eval --format snapshot` and upload the initial timestamped object before continuing the deploy.
- **`mise.toml`**:
  - Add `mise run eval-report` to download/reuse the newest verified prod backup (same pattern as
    `scripts/prod-clone.sh`) and write `data/market-eval.json` via
    `go run ./cmd/eval --format snapshot --out data/market-eval.json`.

## Verification

- Standard checks: `go test -race ./...`, `golangci-lint run ./...`, `actionlint`,
  `shellcheck deploy/*.sh deploy/monitoring/*.sh scripts/*.sh`, and `good-vibes docs lint`.
- **GCS reader & cache behavior (`internal/eval`)**: `httptest` server covering cold list+download, warm TTL hit (0 HTTP
  calls), TTL expiry with unchanged latest object (list only, no media GET), TTL expiry with newer object (downloads and
  swaps), empty prefix / 404 (clean miss), version mismatch / corrupt JSON (clean miss), concurrent `singleflight`
  coalescing, and transient 5xx keeping the last good cached snapshot.
- **CLI round-trip (`cmd/eval`)**: `--print-version` matches `eval.SnapshotVersion`; `--format snapshot --out <file>`
  produces a valid `SnapshotPayload` that loads cleanly via `FileReportSource` and renders in `web.marketEval`.
- **Web & sandbox behavior**: `GET /docs/market-eval` renders the computed-at freshness note when cached and the
  unavailable state when empty; `cmd/server/sandbox_test.go` verifies sandbox bootstrap and reset populate
  `/docs/market-eval` in memory with zero `eval_snapshots` or `eval_game_cache` tables.
- **Migration & monitoring**: `internal/db/migrate_test.go` verifies `0050_drop_eval_cache_tables.sql` drops both tables
  cleanly on both fresh and upgraded databases; `deploy/monitoring` tests pass with the 429 alert intact and the dead
  eval-failure alert removed.
- **Production verification after merge**: Run `workflow_dispatch` on `backup.yml` (or let the next deploy seed the
  prefix), confirm `gs://$LITESTREAM_BUCKET/eval/market-eval-v2/<ts>.json` is created, open `/docs/market-eval` in
  production, and confirm zero `eval snapshot` log lines appear on subsequent page loads.

## Risks

- **GCS list/read transient failure on cold start:** If GCS returns a transient error on the very first visit to
  `/docs/market-eval`, the page renders the unavailable state and retries after a short backoff (or on next visit once
  TTL/error backoff clears) without affecting any other route or cold-start timing.
- **`backup.yml` replay failure:** If a future code change breaks `cmd/eval` on real production data, `backup.yml` fails
  and opens its existing failure issue (and `deploy.yml` fails before `drain.sh` when introducing a new version),
  leaving the previous good report in GCS untouched.
- **GCS object accumulation:** Nightly uploads add ~146 KB/day (~53 MB/year). This is negligible for GCS free-tier
  storage, and the prefix list stays tiny for years; an optional bucket lifecycle rule on `eval/` can be added later if
  desired.
- **Unmigrated old `eval_game_cache` space:** Dropping tables in SQLite frees pages for reuse rather than shrinking the
  file byte-for-byte immediately; Litestream's next compaction and normal writes reclaim the space without risking a
  blocking `VACUUM` during startup.

## TODO

### Phase 1: Snapshot artifact format, CLI output, and GCS/file report reader

Complexity: medium (introduces the versioned snapshot JSON contract, metadata-authenticated GCS prefix listing and
conditional download, TTL + singleflight caching, and local file / in-memory modes across `internal/eval` and
`cmd/eval`)

Risk: low (purely additive code and CLI flags with comprehensive `httptest` and unit coverage; production request and
refresh paths are unchanged)

- [x] Add `SnapshotPayload`, `ReportSource`, `ReportCache`, `GCSReportSource` (reusing the metadata-server bearer token
      pattern from `internal/lease`, listing `eval/market-eval-<SnapshotVersion>/` with `fields=items(name)`, skipping
      media GET when the latest object name is unchanged, 15m revalidation TTL + `singleflight`, and stale-on-error
      fallback), `FileReportSource`, and `ComputeInMemory` in `internal/eval`, with unit and `httptest` coverage.
- [x] Extend `cmd/eval` with `--format snapshot`, `--out <path>`, and `--print-version`, plus tests verifying the
      emitted `SnapshotPayload` round-trips through `FileReportSource` and matches `eval.SnapshotVersion`.

### Phase 2: Switch `/docs/market-eval` to `ReportCache` and remove production background replay

Complexity: medium (coordinates wiring across `cmd/server`, `internal/web`, `internal/refresh`, `internal/config`, and
`cmd/server/sandbox.go` while keeping sandbox and clone working offline)

Risk: medium (changes the production `/docs/market-eval` read path and removes background eval refresh from
`internal/refresh`; GCS integration is mocked in unit tests until deploy)

- [x] Switch `internal/web/market_eval.go` and `web/templates/market_eval.html` to `eval.ReportCache`, replace the
      background-warming card with an unavailable state, update the freshness label to show when it was computed
      (refreshed nightly), and update `internal/web/market_eval_test.go`.
- [x] Wire `eval.ReportCache` in `cmd/server/main.go` (GCS in prod via `LITESTREAM_REPLICA_URL`/`LITESTREAM_BUCKET`,
      optional `EVAL_REPORT_FILE` in `internal/config` for dev/clone), `cmd/server/sandbox.go` (`ComputeInMemory` on
      bootstrap/reset), and `cmd/server/clone.go`; remove `EvalSnapshotSource` and all eval-refresh wiring from
      `internal/refresh` (deleting `internal/refresh/eval_snapshot_test.go`). Update `docs/concepts/data-refresh.md`,
      `docs/concepts/docs-hub.md`, and `docs/reference/config.md`.

### Phase 3: Drop SQLite eval cache tables and clean up dead storage and monitoring

Complexity: low (mechanical migration, dead-code deletion, and monitoring cleanup across `internal/db`, `internal/eval`,
`internal/sandbox`, `internal/prodclone`, and `deploy/monitoring`)

Risk: medium (destructive SQLite migration dropping `eval_game_cache` and `eval_snapshots` plus monitoring alert
removal; verified by migration tests and `deploy/monitoring` tests)

- [x] Add `internal/db/migrations/0050_drop_eval_cache_tables.sql` dropping `eval_game_cache` and `eval_snapshots`,
      delete `internal/db/eval_game_cache*.go`, `internal/db/eval_snapshots*.go`, `internal/eval/game_cache*.go`, and
      unused SQLite persistence in `internal/eval/cache*.go`, remove table references from
      `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, and `internal/prodclone/rewind.go`, and update
      `docs/reference/schema.md`.
- [x] Remove the dead production eval-snapshot-failure metric, policy, dashboard panel, and test assertions in
      `deploy/monitoring/` while keeping the Cloud Run HTTP 429 alert intact.

### Phase 4: Publish versioned reports from backup and deploy workflows and add local task

Complexity: low (pattern-following GitHub Actions and `mise.toml` wiring reusing existing WIF auth, Litestream restore,
and `actions/setup-go`)

Risk: medium (touches production `backup.yml` and `deploy.yml` workflows; statically checked by `actionlint` and
`shellcheck` and verified live on first run)

- [x] Update `.github/workflows/backup.yml` to run `cmd/eval --format snapshot` against the verified `$BACKUP_FILE` and
      upload the immutable timestamped JSON to `gs://$BUCKET/eval/market-eval-<version>/<timestamp>.json`.
- [x] Update `.github/workflows/deploy.yml` to preserve the verified replica from `verify_replica.sh`, check whether
      `gs://$BUCKET/eval/market-eval-<version>/` already has an object, and compute/upload the initial report only when
      missing (before `drain.sh`); add a `mise run eval-report` task in `mise.toml` for local generation from the newest
      verified backup.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
