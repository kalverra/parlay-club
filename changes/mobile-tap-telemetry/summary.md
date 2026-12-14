---
slug: mobile-tap-telemetry
run: 20261214-212510-mobile-tap-telemetry
outcome: done
generated: 2026-12-14T22:01:45Z
---

# Run summary: mobile-tap-telemetry

## Outcome

- Status: done
- Branch: mobile-tap-telemetry
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 7
- Duration: 35m3s
- Cost: $4.70
- Fresh input tokens: 867234
- Cache read tokens: 41266654
- Cache write tokens: 564690
- Output tokens: 249026

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 11124632 | $4.05 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 31822972 | $0.65 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 16m58s | 48% |
| Worker commands | 2m6s | 6% |
| Worker other | 8m27s | 24% |
| Gate checks | 24s | 1% |
| Review | 5m38s | 16% |
| Other | 1m30s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify format` | other | 3 | 29s |
| `good-vibes verify test` | other | 5 | 13s |
| `good-vibes verify lint` | other | 1 | 10s |
| `golangci-lint run ./internal/web/...` | lint | 2 | 8s |
| `go test ./internal/web/ -run 'TestClientTiming' -count=1` | test | 4 | 7s |

## Phases

### Phase 1: Capture the prod-scale benchmark baseline

Tasks:

- [x] Add `BenchmarkPickResultsGameTap`, `BenchmarkHome`, and `BenchmarkGroupWeek` using the existing prod-scale web fixture, extended only for group benchmarks with a second group, current-slip legs, and graded history; add `BenchmarkLoadBoardSignals` with fresh prod-scale NFLverse, roster, game-log, games, and odds data.
- [x] Include `internal/analyzer` in `mise run bench`, update `docs/guides/local-dev.md` with focused six-run and `benchstat` commands, run all old and new benchmarks six times, and save the raw output plus environment metadata in `changes/mobile-tap-telemetry/benchmark-baseline.txt`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

- Added `BenchmarkPickResultsGameTap`, `BenchmarkHome`, and `BenchmarkGroupWeek` to the web package.
- Extended only the group benchmark fixture with a second group, one current-slip leg, and five graded historical slips
  with settled legs. `/` therefore renders the group list, and group week exercises weekly odds, recent slips, and record
  loading.
- Added `BenchmarkLoadBoardSignals` with 14 games, exactly 15,500 odds rows, 2,100 roster players, fresh team profiles,
  three NFLverse player weeks and one JSON game log per resolved active athlete.
- Added the analyzer package to `mise run bench` and pinned `benchstat` in the mise tools.
- Documented focused six-run and before/after `benchstat` commands in `docs/guides/local-dev.md`.
- Ran every old and new tap benchmark six times. Raw output, environment metadata, and summaries are in
  `changes/mobile-tap-telemetry/benchmark-baseline.txt`.
- Verified `go generate ./...`, `golangci-lint run ./...`, `go test -short ./...`, `git diff --check`, and the complete
  `mise run bench` task.

### Phase 2: Instrument group-list and group-overview server phases

Tasks:

- [x] Add nonoverlapping database timing to `home` and `groupWeek`, switch `renderHome` and group week to context-aware renderers, and cover full-page `/`, HTMX `/`, and `/groups/{id}/week` with nonzero phase assertions.

Phase totals: 1 checkpoints, 2m3s, $0.05, 1656067 input / 11507 output / 1552764 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add nonoverlapping database timing to `home` and `groupWeek`, switch `renderHome` and…

- Added narrow `AddDBTiming` spans around the store reads and `EnsureWeekSlips` calls in `home`, `latestWeek`,
  `groupWeekSummary`, `groupWeek`, and `overviewRecordSeason`, leaving auth, authorization lookups, redirects, next-step
  calculation, and overview construction outside them.
- `renderHome` now uses `renderPartialCtx`/`renderPageCtx` with the request context, and `groupWeek` renders through
  `renderPageCtx`, so both routes record `render_ms`.
- Added `TestGroupRoutesRecordPhaseTimings` in `internal/web/home_test.go`, covering full-page `/`, HTMX `/`, and
  `/groups/{id}/week` with nonzero database and render assertions plus an upper bound against total request time.
- Existing HTML, redirect, and active-group tests pass unchanged.

### Phase 3: Collect bounded real-device browser timings

Tasks:

- [x] Add the HTMX, navigation, and paint timing module to `web/static/app.js`, including user-initiated-only request pairing, stale-sample handling, canonical route labels, and one-shot nonblocking beacon delivery; extend the existing static source tests for the listeners, paint fallback, background-request exclusion, and privacy constraints.
- [x] Add authenticated `POST /client-timing` with bounded strict JSON decoding, canonical route allowlisting, structured log output, direct fail-closed user check, exact CSRF exemption, and noise-route logging; cover handler, middleware, CSRF, privacy, and log-level behavior in tests and document the contract in `docs/reference/routes.md` and `docs/concepts/access.md`.

Phase totals: 2 checkpoints, 15m48s, $1.41, 26795968 input / 129401 output / 26141136 cache read / 149043 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add the HTMX, navigation, and paint timing module to `web/static/app.js`, including…

- Added a self-contained client timing module to `web/static/app.js`. It records the pointer or key that started an
  interaction and pairs it with the matching HTMX GET request in a `WeakMap` keyed by the request's xhr. After the swap
  it waits two animation frames and reports tap-to-paint from the settled element.
- Full-page taps store an absolute start in `sessionStorage` under `pc_tap_start` with the destination path and canonical
  route. The next page consumes it exactly once and reports tap-to-FCP, plus response start, response download, DOM
  content loaded, load, and FCP.
- Both kinds send one `navigator.sendBeacon` to `POST /client-timing` with a `v: 1` payload: `kind`, a canonical `route`,
  a `basis`, and bounded optional durations. There is no retry and no fetch fallback, and the payload never carries a raw
  URL, query string, ID, element text, or user detail.
- Sampling is user-initiated only. A single allowlist of user trigger types decides: non-GET requests, HTMX background
  refreshes (live signals, reveals, history restores, page loads), stale tap starts, unknown routes, cross-origin and
  same-path links, modified clicks, and swaps whose settled element is gone all emit nothing.
- Extended `internal/web/static_test.go` with seven source tests covering the HTMX pairing and settled-element liveness,
  the navigation phase set and paint fallback, background-request exclusion, canonical labels, the single bounded beacon,
  stale-entry handling, and payload privacy.

### Task 5: Add authenticated `POST /client-timing` with bounded strict JSON decoding, canonical…

- Added `POST /client-timing` in `internal/web/client_timing.go`. It caps the body at 4 KiB, requires
  `application/json`, decodes strictly (unknown fields, trailing documents, a bad schema version, and any missing or
  out-of-range value are refused), answers 204 with no body, and writes exactly one `client timing` Info log.
- The log carries only `kind`, a canonical `route`, `basis`, and the supplied durations. It never includes the user, a
  raw URL, a query string, an element, or an ID. A refused sample logs nothing.
- Mirrored the 25-label browser allowlist in Go, pinned `v` to `1`, and paired each kind with its milestones
  (`htmx` → `swap-paint`; `navigation` → `fcp` or `dcl`). Every measurement must be finite, nonnegative, and at most
  120000.
- Mounted the route with the other app routes, so it runs behind `CSRF` → `RequireUser` → `Scope`, and added a direct
  user check that fails closed with the existing `/login` or `HX-Redirect` response. Added only the exact
  `POST /client-timing` CSRF exemption and a `/client-timing` entry in `isNoiseRoute`, so the beacon's own request log
  stays at Debug while the sample stays at Info.
- Tests cover valid HTMX and navigation samples and their log fields, eighteen malformed or over-bounds bodies,
  privacy (no name, email, ID, or raw path), signed-out plain and HTMX requests, a shell built with no user seam
  (both response shapes, with nothing logged), the CSRF exemption plus a trailing slash and path prefix that still
  fail, mux-level auth, and the Debug request log. A package-internal test compares the Go allowlist against the labels
  parsed out of `web/static/app.js`.
- Documented the contract in `docs/reference/routes.md` (access, status codes, field table) and the CSRF rationale in
  `docs/concepts/access.md`.

### Phase 4: Aggregate client timings in monitoring and the weekly digest

Tasks:

- [x] Add the labeled `parlay_client_interaction_ms` distribution and client p50/p95 dashboard panels in `deploy/monitoring/`, with validation of the metric filter, extractor, labels, and dashboard JSON.
- [x] Summarize `client timing` logs by kind and normalized route in `scripts/weekly-stats.py` with fixture tests, and update `docs/runbooks/deploy.md` plus `docs/guides/local-dev.md` with production lookup and before/after comparison steps.

Phase totals: 4 checkpoints, 16m35s, $2.99, 13963748 input / 104661 output / 13340264 cache read / 365350 cache write tokens

Checkpoints: task-6, task-7, phase-4-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 6: Add the labeled `parlay_client_interaction_ms` distribution and client p50/p95…

- Added the `parlay_client_interaction_ms` log-based distribution metric to `deploy/monitoring/apply.sh`. It filters on
  the `client timing` message and a present `duration_ms`, extracts the duration, and labels samples by `kind`, canonical
  `route`, and `basis`, with exponential buckets matching the other latency metrics.
- Added Client Tap Latency p50 and p95 panels to `deploy/monitoring/dashboard.json`, grouped by `kind`, `route`, and
  `basis` and placed beside the existing server latency panels. The dashboard now has 13 widgets.
- Added `deploy/monitoring/monitoring_test.go`, a test-only package that pulls the metric JSON out of `apply.sh` and
  checks the filter, value extractor, label extractors, label keys and types, bucket options, and that the script
  actually applies the metric. It also parses `dashboard.json` and checks both client panels' metric filters, grouped
  labels, legends, percentile aligners, and ms axis.
- Updated the panel count and metric list in `apply.sh`'s usage text and the count in `docs/runbooks/deploy.md`.

### Task 7: Summarize `client timing` logs by kind and normalized route in…

- Extended `scripts/weekly-stats.py` with a `client timing` summary. `analyze_client_timing` reads only the exact sample
  message, requires a finite numeric `duration_ms` within the handler's 120-second cap, and groups by kind, canonical
  route, and basis into count, p50, p95, and max. A new `client` report section carries the rows plus a rejected count.
- The text digest gained a **Client taps** table and a rejected-sample line, kept separate from the Cloud Run route
  latency table so beacon HTTP time can never read as tap time. Empty windows print `(no client timing samples)`.
- Added `CLIENT_TIMING_BASES` and `CLIENT_TIMING_ROUTES` to the script as mirrors of `internal/web/client_timing.go`.
  A sample with an unknown route, unknown kind, or a basis the kind cannot have is counted as rejected, never labeled.
- Fixture tests cover three HTMX taps (exact percentiles), a navigation tap on `fcp`, one on `dcl` with no `fcp_ms`, a
  wrong basis-for-kind, a missing duration, a string duration, a negative duration, an unknown route, an unknown kind,
  and unrelated `http request` / `slow sqlite` logs. A drift test parses the Go allowlist and compares it to the Python
  one, so the two lists cannot silently diverge.
- `docs/guides/local-dev.md` documents the six-run `-count=6` before/after commands, the `benchstat` comparison,
  environment metadata to record, and which comparisons are meaningless. `docs/runbooks/deploy.md` gained a **Client tap
  lookup** section (dashboard panels, digest table, `gcloud logging read` filter, basis separation, and the warning that
  the beacon's own request is Debug) and a phone smoke-check bullet in **Verify**. `docs/reference/routes.md` now links
  its beacon section to that lookup.

### Phase review fix

- `scripts/weekly-stats.py` now fetches `client timing` samples with their own log query
  (`resource.type`, service, `jsonPayload.message="client timing"`, and the same start time) and passes them to
  `build_report_from_data` as a separate `client_logs` argument. Client counts and percentiles get the full page budget
  instead of competing with every other Info line in the shared app-log pool.
- The fixture gained a `client_logs` key, and the fixture test passes it through. It also plants a valid-looking sample
  in `app_logs` and asserts the client summary still reports one sample, so the old shared-pool behavior cannot return
  unnoticed.
- Added `test_client_timing_bases_match_go`, which parses `clientTimingBases` out of `internal/web/client_timing.go`
  with the same block-splitting approach as the route test and compares each kind's basis set to
  `weekly_stats.CLIENT_TIMING_BASES`.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
