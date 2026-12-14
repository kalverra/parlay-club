# Design: Measure mobile tap latency end to end

## Key decisions

**Approach:** Establish the new prod-scale benchmarks before changing request behavior. Then fill the missing server
phase timings, collect browser timings with a bounded same-origin beacon, and aggregate the resulting structured logs
through the existing Cloud Monitoring and weekly-stats path. Reuse the current renderer, request timing context,
authentication middleware, and log-based metric setup rather than adding an analytics dependency or telemetry storage.

**Touches:** Benchmark fixtures and the benchmark task; group-list and group-overview timing instrumentation; the
existing browser script and authenticated web routes; structured request logging; monitoring and the weekly digest;
their tests and operator docs. Navigation behavior, analyzer rules, caching, templates' visible content, SQLite schema,
paid refreshes, and SSE behavior must not change.

**Done when:** A six-run baseline exists for every old and new benchmark; `mise run bench` includes board-signal
loading; successful `/` and `/groups/{id}/week` requests report nonzero database and render phases; a real phone's HTMX
and full-page taps produce normalized client-timing logs and Cloud Monitoring distributions; malformed or
unauthenticated beacons cannot write logs; and the docs explain repeatable before/after comparisons and production
lookup.

## Context

`internal/web/pick_test.go` already builds a file-backed fixture with 14 games, 15,500 odds rows, and 2,100 roster
players. Its request helper drives the full handler and checks for a 200 response. The fixture has no picks or graded
history, so the group benchmarks must extend a copy of that state: an empty group prevents `/` from redirecting,
current-slip legs force the weekly odds path, and prior graded slips exercise recent-results and record loading.

`analyzer.LoadBoardSignals` takes a concrete store and performs the real team-profile, targeted player-week, roster,
player-game-log, weekly odds, sharp benchmark, and market quote work. Its benchmark therefore needs fresh NFLverse sync
state, several player weeks per active athlete, and JSON game logs. Setup stays outside the timed loop; every iteration
calls the public loader with the same complete week and resolved player IDs.

`internal/web.PhaseTimings` is attached by HTTP middleware. `AddDBTiming`, `AddRenderTiming`, and the context-aware
render helpers feed both request logs and non-prod `Server-Timing`. `home` and `groupWeek` currently use the
background-context render wrappers and do not add database time. Instrumentation must stop before view building or
template rendering so phases do not overlap.

The browser already ships one shared script on every page. HTMX emits request and swap events, while Navigation Timing
and Paint Timing expose the browser-side phases. A beacon handler is observability-only: it does not mutate application
state, but it still sits behind the signed-in request boundary and validates every field before logging. Cloud Run
request logs already contain the beacon's own HTTP request; the structured `client timing` log must contain only the
normalized route and numeric measurements, never a raw URL or user identity.

```mermaid
flowchart LR
  Bench["Prod-scale fixtures"] --> WebBench["Web handler benchmarks"]
  Bench --> SignalBench["Public signal-loader benchmark"]
  Request["Authenticated request"] --> Phases["PhaseTimings"]
  Phases --> ServerLog["http request log"]
  Browser["Shared browser script"] --> Beacon["Bounded client-timing beacon"]
  Beacon --> ClientLog["client timing log"]
  ServerLog --> Monitor["Existing Cloud Monitoring"]
  ClientLog --> Monitor
  ClientLog --> Stats["Weekly digest"]
```

## Approach

### 1. Benchmark the exact taps before instrumentation

Add `BenchmarkPickResultsGameTap` beside the existing pick benchmarks, targeting
`/slips/{id}/pick/results?game={gameID}`. Reuse `benchmarkPickRequest` so response status and allocation reporting stay
consistent with `BenchmarkPickBoard`, `BenchmarkPickSlate`, and `BenchmarkPickDetail`.

Add a web benchmark fixture decorator that starts from `newProdScalePickFixture` and adds:

- A second group belonging to the same user, with no current slip. This makes `/` render the group list instead of
  taking its single-group redirect.
- One current-slip leg on the first game. This makes the group overview load weekly odds and build its fair-probability
  views while leaving the existing pick benchmarks' empty-slip setup unchanged.
- Five graded slips in earlier weeks with settled legs. These exercise recent-slip and group-record queries without
  becoming additional current-week spotlights.

Use that fixture for `BenchmarkHome` (`GET /`) and `BenchmarkGroupWeek` (`GET /groups/{id}/week`). Both use the same
request helper and fail on redirects or errors rather than silently benchmarking the wrong response.

Add `BenchmarkLoadBoardSignals` in `internal/analyzer`. Its fixture uses the same production scale: 14 games,
approximately 15,500 odds rows, 2,100 roster players, three recent player-week rows per active athlete, fresh team-week
rows and sync state, and one JSON game log per active athlete. Build the board once during setup to obtain the resolved,
deduplicated player IDs. Each timed iteration calls `analyzer.LoadBoardSignals` with all games and those IDs and
verifies that game and player results are nonempty. Add `./internal/analyzer` to `mise run bench`.

Run the old and new benchmarks together with `-benchmem -count=6`, preserving raw output in the change folder. Use
`benchstat` for the summary and record the commit, Go version, platform, and CPU. The baseline is a regression
reference, not a performance assertion in CI.

```mermaid
sequenceDiagram
  participant Dev as Developer
  participant Go as Go benchmarks
  participant Raw as baseline.txt
  participant BS as benchstat
  Dev->>Go: six runs, all old + new benchmarks
  Go->>Raw: ns/op, B/op, allocs/op
  Dev->>BS: raw runs
  BS-->>Dev: median and variation baseline
```

### 2. Complete group-route phase timings

In `home` and `groupWeek`, add `AddDBTiming` around actual store and `EnsureWeekSlips` calls, including the calls inside
`latestWeek`, `groupWeekSummary`, and `overviewRecordSeason`. Render through `renderPartialCtx`/`renderPageCtx` using
the request context. Keep authentication, authorization, redirects, next-step calculation, and overview construction
outside the database spans. On early errors, preserve the existing response behavior; successful requests are the
required timing path.

Change `renderHome` to choose the context-aware partial or full-page renderer. `groupWeek` calls `renderPageCtx`
directly. Tests attach `WithPhaseTimings`, drive both full-page and HTMX home requests plus group week, and assert that
database and render durations are nonzero. Existing HTML and group-cookie assertions remain unchanged.

### 3. Measure browser tap, paint, and navigation phases

Extend `web/static/app.js` with a small telemetry module that has no application-state responsibilities.

For HTMX, capture the pointer-down or keyboard-click start time for the initiating element. On `htmx:beforeRequest`,
carry that start time to the request's swap target; on `htmx:afterSwap`, wait two `requestAnimationFrame` callbacks so
the swapped content has had an opportunity to paint, then report tap-to-paint. Use `performance.now()` within the page
and weak maps for pending state. Missing starts, non-GET requests, stale entries, and swaps without a known target are
ignored rather than reported with misleading durations.

For full-page navigation, capture same-origin, unmodified left-click/pointer intent on ordinary links and save an
absolute start timestamp (`performance.timeOrigin + performance.now()`) plus the destination path in `sessionStorage`.
On the next page, consume the entry once and combine it with buffered FCP when available. Report tap-to-FCP, response
start, response download, DOM content loaded, load completion, and FCP. If FCP is unavailable, use DOM content loaded as
the fallback and mark the bounded `basis` value so the two measurements are never mixed silently. Discard stale or
cross-origin entries.

Normalize known destination paths in the browser to canonical routes before creating a payload. Send compact JSON with
`navigator.sendBeacon` to `POST /client-timing`; do not retry or add a fetch fallback, because either can duplicate
samples and Cloud Run work. Each payload contains a schema version, `kind` (`htmx` or `navigation`), canonical `route`,
`basis`, and a fixed set of optional numeric fields. The browser never sends raw URLs, user names, email addresses,
element text, query strings, user agents, or separate player/game/group/slip identifiers.

The authenticated handler:

- Limits the request body to 4 KiB, requires JSON, rejects unknown fields, and returns 204 without a response body on
  valid samples.
- Accepts only known kinds and finite, nonnegative durations up to 120 seconds; omit absent optional phases from the
  log.
- Accepts only canonical routes from the same allowlist, such as `/slips/{id}/pick/results` and `/groups/{id}/week`;
  reject unknown routes rather than creating unbounded labels.
- Emits one `client timing` structured log with `kind`, canonical `route`, `basis`, and supplied measurements. It
  performs no application-store call and does not include the user in the log.
- Sits inside the existing CSRF → RequireUser → Scope chain, with a direct user check so a future remount fails closed.
  Add only exact `POST /client-timing` to the CSRF exemptions because `sendBeacon` cannot set `HX-Request`; the endpoint
  is authenticated, non-mutating, bounded, and protected by SameSite session cookies.
- Returns the existing authentication response for signed-out requests and does not turn telemetry failures into visible
  application errors. Add the endpoint to `isNoiseRoute` so its ordinary HTTP request log is Debug while the dedicated
  client-timing sample remains Info.

```mermaid
sequenceDiagram
  participant User as Phone
  participant JS as Browser telemetry
  participant HX as HTMX / navigation
  participant EP as Beacon handler
  participant Log as Cloud Logging
  User->>JS: pointer / keyboard intent
  JS->>HX: start timestamp
  HX-->>JS: swap or destination paint
  JS->>EP: bounded JSON beacon
  EP->>EP: authenticate, validate, normalize route
  EP->>Log: client timing + numeric phases
  EP-->>JS: 204
```

### 4. Aggregate production timings without storing samples

Add a `parlay_client_interaction_ms` log-based distribution metric filtered on `message="client timing"` and a present
`duration_ms`, with bounded labels for `kind`, canonical `route`, and `basis`. Add dashboard p50/p95 views for client
taps beside the existing server latency panels. Navigation phase fields remain queryable in Cloud Logging; no alert is
added until a real baseline exists.

Extend `scripts/weekly-stats.py` to summarize valid `client timing` entries by kind, normalized route, and basis with
count, p50, p95, and max. Keep this separate from Cloud Run request-latency aggregation so beacon HTTP duration is never
mistaken for tap duration. Add fixtures covering normalized labels, missing optional fields, malformed values, and
exclusion of unrelated logs.

Update the local development guide with the six-run/benchstat workflow, the routes reference with the beacon's access
and validation contract, and the deploy runbook with the new dashboard and weekly-digest fields. Run the monitoring
apply script only as an explicit deployment step, not from tests.

## Verification

- Standard gate: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`; run `shellcheck` for
  changed shell files and the Python weekly-stats unit tests.
- Baseline: six runs of all web pick/group benchmarks and `BenchmarkLoadBoardSignals`, saved with environment metadata;
  confirm every benchmark returns 200 or nonempty signals and appears in `mise run bench`.
- Server phases: full-page `/`, HTMX `/`, and `/groups/{id}/week` report nonzero database and render time while
  preserving status, body, redirects for other fixtures, and active-group behavior.
- HTMX browser behavior: pointer and keyboard starts correlate with the correct target; double-rAF reporting occurs
  after swap; concurrent requests do not share starts; stale, failed, non-GET, and unknown-target requests emit nothing.
- Navigation browser behavior: immediate same-origin navigations report tap and navigation phases; FCP fallback is
  labeled; stale, cross-origin, modified-click, and query-string cases do not leak data or produce misleading samples.
  Static source assertions cover the listeners and background-request exclusion; a real phone verifies actual paint
  behavior.
- Beacon handler and middleware: valid samples log canonical routes and numeric fields with 204; signed-out, oversized,
  malformed, unknown-field, invalid-kind/route, negative, non-finite, and over-limit samples are rejected; no test
  observes a raw ID or user identity in the log. Exact-path CSRF tests prove the beacon passes without HTMX headers, a
  trailing slash does not bypass CSRF, unrelated POSTs still fail, and the noise-route log stays Debug.
- Monitoring/reporting: metric filters extract only interaction samples, dashboard JSON validates, and weekly-stats
  fixtures produce correct client percentiles without mixing them into server route latency.
- Production smoke check after deploy: make one HTMX game tap and one full-page group tap on a phone, find both
  structured logs, and confirm the metric and weekly digest aggregate them.

## Risks

- **Benchmark fixture drift:** A redirect or empty state could make a benchmark look fast while measuring the wrong
  work. Status checks, a second group, current legs, graded history, and nonempty signal assertions make the intended
  path explicit.
- **Misleading paint timing:** Swap completion is not necessarily paint, and FCP support varies. Double-rAF, a labeled
  fallback, absolute cross-page timestamps, and stale-sample limits prevent false precision; trends matter more than
  individual samples.
- **Log volume and instance wakeups:** A beacon per interaction adds requests. Collection stays on pages already being
  used, payloads are tiny, no polling or retries are added, and production volume is checked in the weekly digest before
  considering sampling.
- **Privacy or cardinality leak:** Raw paths could expose object IDs or create unbounded metric labels. The browser and
  handler share a fixed canonical-route allowlist, unknown routes are rejected, and logs contain no user or element
  data.
- **Telemetry affecting app behavior:** JavaScript errors or rejected beacons must not block navigation or HTMX. The
  module fails soft, uses passive/capture listeners without preventing defaults, and handler tests cover validation
  independently.

## TODO

### Phase 1: Capture the prod-scale benchmark baseline

Complexity: medium (Requires realistic cross-package fixtures and proof that each benchmark exercises the intended route
or signal-loading path rather than an empty state.)

Risk: low (Changes are confined to tests, the benchmark task, and developer docs; status and nonempty-result checks make
fixture mistakes visible.)

- [x] Add `BenchmarkPickResultsGameTap`, `BenchmarkHome`, and `BenchmarkGroupWeek` using the existing prod-scale web
      fixture, extended only for group benchmarks with a second group, current-slip legs, and graded history; add
      `BenchmarkLoadBoardSignals` with fresh prod-scale NFLverse, roster, game-log, games, and odds data.
- [x] Include `internal/analyzer` in `mise run bench`, update `docs/guides/local-dev.md` with focused six-run and
      `benchstat` commands, run all old and new benchmarks six times, and save the raw output plus environment metadata
      in `changes/mobile-tap-telemetry/benchmark-baseline.txt`.

### Phase 2: Instrument group-list and group-overview server phases

Complexity: low (Follows the existing PhaseTimings and context-aware renderer pattern in two closely related handlers.)

Risk: low (Successful-request timing is directly testable and existing handler tests cover response and authorization
behavior.)

- [x] Add nonoverlapping database timing to `home` and `groupWeek`, switch `renderHome` and group week to context-aware
      renderers, and cover full-page `/`, HTMX `/`, and `/groups/{id}/week` with nonzero phase assertions.

### Phase 3: Collect bounded real-device browser timings

Complexity: high (Correlating pointer intent with HTMX swaps and cross-page paint requires careful browser event
lifecycle handling, while the new authenticated beacon must enforce validation and privacy boundaries.)

Risk: medium (Browser paint behavior has partial automated coverage, but telemetry is read-only, fails soft, and has
strong handler validation and structured-log tests.)

- [x] Add the HTMX, navigation, and paint timing module to `web/static/app.js`, including user-initiated-only request
      pairing, stale-sample handling, canonical route labels, and one-shot nonblocking beacon delivery; extend the
      existing static source tests for the listeners, paint fallback, background-request exclusion, and privacy
      constraints.
- [x] Add authenticated `POST /client-timing` with bounded strict JSON decoding, canonical route allowlisting,
      structured log output, direct fail-closed user check, exact CSRF exemption, and noise-route logging; cover
      handler, middleware, CSRF, privacy, and log-level behavior in tests and document the contract in
      `docs/reference/routes.md` and `docs/concepts/access.md`.

### Phase 4: Aggregate client timings in monitoring and the weekly digest

Complexity: medium (Coordinates log-based metric extraction, dashboard queries, and independent client-log aggregation
while keeping browser and server latency measures distinct.)

Risk: medium (Monitoring and production reporting have weaker end-to-end automation than handlers; fixture tests, JSON
and shell validation, and an explicit post-deploy smoke check limit the blast radius.)

- [x] Add the labeled `parlay_client_interaction_ms` distribution and client p50/p95 dashboard panels in
      `deploy/monitoring/`, with validation of the metric filter, extractor, labels, and dashboard JSON.
- [x] Summarize `client timing` logs by kind and normalized route in `scripts/weekly-stats.py` with fixture tests, and
      update `docs/runbooks/deploy.md` plus `docs/guides/local-dev.md` with production lookup and before/after
      comparison steps.

## Reviews

- [x] Phase 4 review: claude@claude-sonnet-5-5
- [x] Final review: claude@claude-sonnet-5-5
