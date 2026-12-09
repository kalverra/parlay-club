---
slug: perf-and-cost-hardening
run: 20261209-020026-perf-and-cost-hardening
outcome: done
generated: 2026-12-09T02:51:02Z
---

# Run summary: perf-and-cost-hardening

## Outcome

- Status: done
- Branch: perf-and-cost-hardening
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 14 of 14
- Phases: 6
- Checkpoints: 15
- Duration: 48m33s
- Cost: $—
- Fresh input tokens: 1817214
- Cache read tokens: 19496006
- Cache write tokens: 0
- Output tokens: 222553

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 16092759 | $— |
| gemini-4-neon-medium | 5443014 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 42m47s | 88% |
| Gate checks | 35s | 1% |
| Review | 3m23s | 7% |
| Other | 1m48s | 4% |

## Phases

### Phase 1: Slim slip partial handlers and scope slip signals

Tasks:

- [x] Refactor `activity` and `shareCard` in `internal/web/slips.go` to load only the data each template needs instead of calling `slipPageData`, with handler tests verifying rendered output equivalence and confirming `OddsForWeek` is not called.
- [x] Update `analyzer.LoadSlipSignals` in `internal/analyzer/signals.go` to load odds only for the slip's `games` instead of scanning the full week, with unit tests verifying identical `ReviewSlip` results on multi-game weeks.

Phase totals: 2 checkpoints, 8m5s, $—, 3491927 input / 37646 output / 3251721 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Refactor `activity` and `shareCard` in `internal/web/slips.go` to load only the data…

- Refactored `activity` in `internal/web/slips.go` to load only `Store.ActivityForSlip` and map rows with `activityViews`, bypassing `slipPageData` and all odds, game, leg, vote, and review queries.
- Refactored `shareCard` in `internal/web/slips.go` to call `shareCardData` (`buildSlipPage` with `includeExtras: false`), skipping `ActivityForSlip`, `VotesForSlip`, `siblingSlips`, `EnsureSlipShareToken`, `lockedNextKickoff`, and `highlightsURL`.
- Updated `changes/perf-and-cost-hardening/design.md` (`Approach` §1) to reflect that `slip-share-card` renders `slip-review`, leg review pills, and split-line badges.
- Added `TestActivityPartialEquivalenceAndNoOddsQuery` and `TestShareCardPartialEquivalence` in `internal/web/slips_unit_test.go` verifying byte-for-byte HTML equivalence with `slipPageData` and confirming `activity` never queries `odds`.

### Task 2: Update `analyzer.LoadSlipSignals` in `internal/analyzer/signals.go` to load odds only…

- Added `Store.OddsForGames` in `internal/db/odds.go` backed by a shared `oddsForGames` helper (reused by `OddsForGamesMarket`) to load current odds for a deduplicated slice of game IDs without filtering out `NULL` lines.
- Updated `loadSignals` in `internal/analyzer/signals.go` (used by `LoadSlipSignals` and `LoadBoardSignals`) to call `store.OddsForGames` for the passed `games` instead of scanning the full week via `store.OddsForWeek`.
- Added unit tests for `Store.OddsForGames` in `internal/db/odds_test.go` and `TestLoadSlipSignalsScopesOddsToSlipGames` in `internal/analyzer/signals_test.go` verifying identical `ReviewSlip` output on multi-game weeks.

### Phase 2: In-memory week odds and pick-board caching

Tasks:

- [x] Add a thread-safe in-memory `OddsForWeek` cache and `OddsVersion()` counter to `internal/db/store.go` and `internal/db/odds.go` that invalidates on committed `UpsertOdds` writes and bypasses cache inside open transactions, with `-race` unit tests for hit, invalidation, and rollback.
- [x] Add an in-memory `(weekID, homeBook, oddsVersion)` base board cache in `internal/web/pick.go` that overlays per-viewer `mine` legs in memory across `pickPageData`, `pickSlateData`, and `pickResults`, with tests verifying cache reuse and immediate reflection of leg adds/deletes.

Phase totals: 2 checkpoints, 5m17s, $—, 3942305 input / 39121 output / 3696860 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add a thread-safe in-memory `OddsForWeek` cache and `OddsVersion()` counter to…

- Added a pointer-backed thread-safe `oddsCache` and `OddsVersion()` to `Store` in `internal/db/store.go`, shared across `WithLogger` and `Tx` copies.
- Updated `Store.OddsForWeek` in `internal/db/odds.go` to serve cloned slices from the in-memory cache outside open transactions and bypass the cache when `s.tx != nil`.
- Wired `Store.UpsertOdds` and `Store.Tx` to track odds writes via `txOddsDirty` and invalidate `oddsCache` (bumping `OddsVersion`) only after `tx.Commit()` succeeds.
- Added `-race` unit tests in `internal/db/odds_test.go` (`TestOddsForWeekCacheHitInvalidationAndRollback` and `TestOddsForWeekCacheConcurrent`) covering cache hits, slice-mutation isolation, commit invalidation, transaction bypass, rollback safety, and concurrent reads/writes.

### Task 4: Add an in-memory `(weekID, homeBook, oddsVersion)` base board cache in…

- Extracted `board.OverlayMine` in `internal/board/board.go` so `BuildWithOptions` and the web cache share one pick/drift overlay path.
- Added a thread-safe `pickBoardCache` keyed by `(weekID, homeBook)` and validated against `Store.OddsVersion()` on `slipHandlers` in `internal/web/slips.go` and `internal/web/pick.go`.
- Updated `pickPageData` and `pickSlateData` (and `pickResults` via `pickPageData`) to reuse cached base board rows via `pickBoardRows`, filter to the slip's upcoming games at `now`, and overlay per-viewer `mine` legs in memory.
- Added `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go` verifying cache reuse across `pickPageData`, `pickSlateData`, and `pickResults`, immediate reflection of leg adds/deletes, multi-user isolation, and `UpsertOdds` invalidation.

### Phase 3: Cap non-live SSE streams, gzip HTML, add `/robots.txt`, and redact API keys

Tasks:

- [x] Add a 15-minute `maxIdleLifetime` hard cap on non-live streams in `internal/live/stream.go` with a fake-clock test in `internal/live/stream_test.go`, and update `docs/concepts/live-updates.md` to document the cap.
- [x] Add response gzip middleware (bypassing SSE) and an unauthenticated `GET /robots.txt` (`Disallow: /`) route in `cmd/server/main.go` with tests, and update `docs/reference/routes.md`.
- [x] Redact `apiKey` query values from `*url.Error` transport errors in `internal/ingest/odds/client.go` with a unit test in `internal/ingest/odds/client_test.go`.

Phase totals: 3 checkpoints, 4m29s, $—, 2375217 input / 28608 output / 2138621 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add a 15-minute `maxIdleLifetime` hard cap on non-live streams in…

- Added `maxIdleLifetime` (15 minutes) to `internal/live/stream.go` and armed a non-resetting `maxDeadline` timer for non-live streams in `ServeSlipWithOptions` that emits `event: bye` and closes the stream when it fires.
- Added `TestStreamSaysByeAtMaxIdleLifetime` in `internal/live/stream_test.go` using `fakeClock`, verifying that repeated `slip-updated` and `board-updated` events do not prevent the 15-minute hard cap from closing a non-live stream with `bye`.
- Updated `docs/concepts/live-updates.md` to document the 15-minute `maxIdleLifetime` hard cap on non-live streams.

### Task 6: Add response gzip middleware (bypassing SSE) and an unauthenticated `GET /robots.txt`…

- Added `withGzip` middleware (`gzip.BestSpeed`, `sync.Pool` writer reuse, 1 KB minimum threshold) in `cmd/server/main.go` wrapping `newMux`, bypassing SSE streams (`/events` and `Accept: text/event-stream`), `/static/`, `HEAD`, already-encoded responses, and bodyless status codes while preserving `http.Flusher` and `Unwrap`.
- Registered an unauthenticated `GET /robots.txt` handler in `newMux` returning `User-agent: *\nDisallow: /\n` with `text/plain; charset=utf-8` and `Cache-Control: public, max-age=86400`.
- Added `TestMuxServesRobotsWithoutAuth` and `TestGzipMiddleware` in `cmd/server/main_test.go`.
- Updated `docs/reference/routes.md` to document `GET /robots.txt` and `withGzip`.

### Task 7: Redact `apiKey` query values from `*url.Error` transport errors in…

- Added `redactURLError` and `redactAPIKey` in `internal/ingest/odds/client.go` and applied `redactURLError` to request-build and `httpClient.Do` errors in `Client.get` so `*url.Error.URL` replaces any `apiKey` query value with `REDACTED` while preserving wrapped sentinel errors.
- Added `TestClientRedactsAPIKeyFromTransportErrors` in `internal/ingest/odds/client_test.go` verifying that a canceled request preserves `context.Canceled` and does not expose `testAPIKey` in `err.Error()` or `url.Error.URL`.

### Phase 4: Tune Litestream and switch deployment defaults to `us-east1`

Tasks:

- [x] Update `deploy/litestream.yml` (`sync-interval: 30s`, L1 compaction `15m`) and `deploy/entrypoint.sh` (`-integrity-check quick`), and update `docs/concepts/persistence.md` to match.
- [x] Switch default `REGION` to `us-east1` in `deploy/setup.sh`, update `docs/guides/gcp-setup.md` and `docs/runbooks/deploy.md` for `us-east1`, and verify `actionlint` passes on `.github/`.

Phase totals: 2 checkpoints, 1m8s, $—, 608368 input / 7540 output / 503543 cache read / 0 cache write tokens

Checkpoints: task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Update `deploy/litestream.yml` (`sync-interval: 30s`, L1 compaction `15m`) and…

- Set `sync-interval: 30s` and L1 compaction interval to `15m` in `deploy/litestream.yml`.
- Changed `litestream restore` in `deploy/entrypoint.sh` from `-integrity-check full` to `-integrity-check quick`.
- Updated `docs/concepts/persistence.md` to match the new sync interval, L1 compaction level, and quick integrity check.

### Task 9: Switch default `REGION` to `us-east1` in `deploy/setup.sh`, update…

- Switched the default `REGION` from `us-east4` to `us-east1` in `deploy/setup.sh` (usage help and variable default).
- Updated `docs/guides/gcp-setup.md` and `docs/runbooks/deploy.md` to reference `us-east1` instead of `us-east4`.
- Verified `good-vibes verify actionlint` passes on `.github/` and `docs/guides/gcp-setup.md` / `docs/runbooks/deploy.md` have no `good-vibes docs lint` issues.

### Phase 5: Minimal free Cloud Monitoring dashboard, alerts, and weekly stats script

Tasks:

- [x] Add `deploy/monitoring/dashboard.json` (6-panel Cloud Run + GCS dashboard) and `deploy/monitoring/apply.sh` (idempotent setup for the dashboard, email notification channel, memory >70%, 5xx >=3, refresh-failure log metric alert, and billing budget email), and link them from `docs/runbooks/deploy.md`.
- [x] Add `scripts/weekly-stats.py` (stdlib-only 7-day digest of slow routes, errors, cold starts, `slow sqlite` counts, Litestream snapshot/GCS size, paid API calls, and estimated monthly spend) and wire a `stats` task in `mise.toml`.

Phase totals: 2 checkpoints, 3m45s, $—, 2017931 input / 34671 output / 1828054 cache read / 0 cache write tokens

Checkpoints: task-10, task-11 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Add `deploy/monitoring/dashboard.json` (6-panel Cloud Run + GCS dashboard) and…

- Added 6-panel Cloud Monitoring dashboard in `deploy/monitoring/dashboard.json` covering Cloud Run request latency (p50/p95), startup latency (p95) and instance count, memory and CPU utilization (p95), daily billable instance time, HTTP 4xx/5xx counts, and GCS bucket bytes plus `ListObjects`/`WriteObject` Class A ops.
- Added idempotent `deploy/monitoring/apply.sh` to create/update the email notification channel, dashboard (with `etag` update support), `parlay_refresh_failures` log-based metric, three alert policies (memory >70% for 5m, HTTP 5xx >=3 in 5m, refresh/prefill failures >=1 in 15m), and the `$5` monthly billing budget notification channel link.
- Linked `deploy/monitoring/apply.sh` and `deploy/monitoring/dashboard.json` from `docs/runbooks/deploy.md`.

### Task 11: Add `scripts/weekly-stats.py` (stdlib-only 7-day digest of slow routes, errors, cold…

- Added stdlib-only `scripts/weekly-stats.py` that uses `gcloud auth print-access-token` to query Cloud Logging, Cloud Monitoring, and Cloud Storage for the last 7 days (configurable via `--days`) and prints a compact digest of top slow non-SSE routes (p50/p95/max + response MB), 4xx/5xx counts, cold starts, `slow sqlite` counts, paid Odds/Parlay API refresh calls, Litestream snapshot/GCS bucket size, and projected 30-day GCP spend vs. free-tier limits.
- Added `--from-fixture` and `--json` flags to `scripts/weekly-stats.py` plus unit tests in `scripts/weekly_stats_test.py` (`python3 -m unittest -v scripts/weekly_stats_test.py` passes).
- Wired `tasks.stats` in `mise.toml` (`mise run stats`).

### Phase 6: Production DB vacuum, GCS cleanup, `us-east1` cutover, and alert activation

Tasks:

- [x] Restore a read-only local copy of the live `parlay-recovered-20261130` replica, measure `page_count`, `freelist_count`, and `api_bodies` size per source key, and decide whether `VACUUM` alone brings `parlay.db` well under 150 MB or if old `api_responses` should also be pruned.
- [x] Provision `us-east1` infrastructure (GCS bucket, Artifact Registry repo, IAM bindings), drain `us-east4`, back up and `VACUUM` `parlay.db`, seed the `us-east1` Litestream replica, update GitHub vars (`GCP_REGION`, `LITESTREAM_BUCKET`, `LITESTREAM_REPLICA_URL`), deploy to `us-east1`, and cut over `parlay.hamricklabs.io`.
- [x] Run `deploy/monitoring/apply.sh` and `mise run stats` to activate the dashboard/alerts and verify `/readyz`, cold-start time, partial latencies, and snapshot size in `us-east1`, then delete the `us-east4` Cloud Run service, Artifact Registry repo, and legacy `us-east4` GCS bucket/prefixes once stable.

Phase totals: 4 checkpoints, 24m35s, $—, 8591435 input / 68705 output / 7839844 cache read / 0 cache write tokens

Checkpoints: task-12, task-13, task-14, final Review fixes: 0 Integration checks: 0

#### Done

### Task 12: Restore a read-only local copy of the live `parlay-recovered-20261130` replica…

- Restored a local read-only copy of `gs://parlay-club-parlay-litestream/parlay-recovered-20261130` (via latest L9 snapshot `0000000000000001-000000000000082f.ltx` plus L1/L0 deltas through `0000000000000831`) and verified `PRAGMA integrity_check` = `ok`.
- Measured `page_size = 4096`, `page_count = 62347` (244 MiB), `freelist_count = 3` (12 KiB).
- Measured `api_bodies` at 8,220 rows / 206.40 MiB compressed (2,117.94 MiB uncompressed): `espn` 195.94 MiB (7,230 bodies, led by `espn:scoreboard` at 38.63 MiB and `espn:summary:*` polling snapshots), `odds` 10.13 MiB (414 bodies), and `weather` 0.16 MiB (572 bodies).
- Tested `VACUUM` alone on a copy: only shrank `parlay.db` to 242 MiB (`page_count = 61997`). Confirmed that pruning `api_responses` older than 7 days (keeping the latest row per `(source, key)`) and deleting orphaned `api_bodies` before `VACUUM` brings `parlay.db` down to 119 MiB (`page_count = 30484`), well under 150 MB.

### Task 13: Provision `us-east1` infrastructure (GCS bucket, Artifact Registry repo, IAM…

- Provisioned `us-east1` infrastructure via `REGION=us-east1 BUCKET=parlay-club-parlay-litestream-east1 ./deploy/setup.sh parlay-club 018485-7DCA50-73133B` (bucket `gs://parlay-club-parlay-litestream-east1`, Artifact Registry repo `parlay-club`, Cloud Tasks queue `parlay-club-reminders`, and IAM bindings).
- Drained `parlay-club` in `us-east4` (`--scaling=0`) and waited for `writer.lock` release, then restored `parlay-recovered-20261130`, backed up the raw 244 MiB database to `gs://parlay-club-parlay-litestream-east1/backups/parlay-pre-vacuum-20261209.db`, pruned >7-day `api_responses` and orphaned `api_bodies`, and ran `VACUUM` + `PRAGMA integrity_check` (`ok`, shrinking `parlay.db` to 119 MiB with all 6 users, 4 groups, 29 slips, 81 legs, and 8 weeks intact).
- Seeded the compacted Litestream LTX snapshot (103.2 MiB) into `gs://parlay-club-parlay-litestream-east1/parlay.db/` and verified local restore integrity.
- Updated GitHub repository variables (`GCP_REGION=us-east1`, `LITESTREAM_BUCKET=parlay-club-parlay-litestream-east1`, `LITESTREAM_REPLICA_URL=gs://parlay-club-parlay-litestream-east1/parlay.db`), built and pushed `us-east1-docker.pkg.dev/parlay-club/parlay-club/parlay-club:perf-and-cost-hardening`, deployed `parlay-club` in `us-east1` (`https://parlay-club-424437296088.us-east1.run.app`, `/readyz` `200 ok`, `/robots.txt` `200`, `/login` gzipped), and moved the `parlay.hamricklabs.io` domain mapping from `us-east4` to `us-east1` (`DomainRoutable: True`, `CertificatePending`).

### Task 14: Run `deploy/monitoring/apply.sh` and `mise run stats` to activate the dashboard/alerts…

The worker wrote no notes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
