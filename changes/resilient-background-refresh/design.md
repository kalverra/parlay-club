# Design: Resilient background refresh and bounded concurrency

## Key decisions

- **Approach:** Add a shared `internal/ingest/retry` `http.RoundTripper` (per-attempt timeout, bounded retries on
  `429`/`5xx`/transient errors, `Retry-After` respect, immediate parent-context cancellation) wired only to free ingest
  clients (`espn`, `weather`, `nflverse`), raise `bulkClient`'s per-attempt timeout to 45s, and route `Kick`,
  `RunPrefill`, and `RunOnce` through a three-lane scheduler (`laneFast` 4-worker pool, serialized `laneWeather` with a
  short inter-request pace, and isolated `laneBulk` with a 90s source timeout). Ruled out raising the global 30s timeout
  (keeps SQLite lock contention and Open-Meteo `429` bursts), batching Open-Meteo URLs (breaks per-game kickoff windows,
  archive keys, and sandbox replay fixtures), and retrying metered odds clients (risks double-spending credits on
  timeouts).
- **Touches:** `internal/ingest/retry` (new), `cmd/server/main.go` (client wiring), `internal/refresh` (source lanes,
  bulk timeout, paced weather queue, unified pass runner), and `docs/concepts/data-refresh.md`. Must not change metered
  odds clients (`internal/ingest/odds`), paid credit floors, `SyncLive` / `KickPickLines` / `KickSlipExportEnrich`,
  sandbox replay URLs/fixtures, SQLite schema/transactions, or alert policies.
- **Done when:** A cold-start `Kick`, `RunPrefill`, or `RunOnce` with 65+ stale sources caps fast ESPN/grade work at 4
  concurrent workers, serializes due Open-Meteo fetches with an inter-request gap (0ms delay for skipped/fresh games),
  runs `nflverse` in its own 90s bulk lane with 45s per-attempt HTTP timeout without starving fast sources, retries
  transient `429`/`5xx`/timeout errors on free clients (honoring `Retry-After`) while leaving metered odds clients
  retry-free, and drains immediately on `Shutdown`.

## Context

Today's refresh and ingest wiring has three structural gaps that combine on cold starts:

1. **Unbounded fan-out in `Kick` and `RunOnce`:** `internal/refresh/refresh.go` runs `freeSourcesFor` with one goroutine
   per source in `kick()` (line 500) and `RunOnce()` (line 630). On a cold start with 16 games, 32 rosters, summaries,
   weather, `nflverse`, `grade`, and slip-leg gamelogs, ~65+ goroutines start at once and contend on SQLite's single
   writer connection (`SetMaxOpenConns(1)`, `busy_timeout(5000)`). `RunPrefill` already uses
   `runBoundedSources(..., prefillConcurrency)` (4 workers), but mixes all source types in one pool.
2. **No weather pacing:** Open-Meteo requests fire concurrently in both `Kick` (up to all outdoor games) and
   `RunPrefill` (up to 4 concurrent workers), tripping `/v1/forecast` burst `429`s. Per-game URLs are keyed to each
   game's 3-hour kickoff window (`weather:{gameID}`), which `archive.Transport` and `internal/sandbox` replay fixtures
   depend on.
3. **Tight shared timeouts and zero retries:** `cmd/server/main.go` sets `ingestTimeout = 10s` on `ingestClient`, and
   `newBulkClient` copies that 10s timeout onto `bulkClient` for `nflverse` (overriding
   `nflverse.defaultTimeout = 30s`). Inside `internal/refresh`, every source—including `nflverse`'s 5-CSV download and
   transaction—shares `syncTimeout = 30s`. None of the free ingest clients retry transient `429`, `5xx`, or
   network/attempt timeouts; any single error logs a failure and puts the source in 5-minute backoff.

```mermaid
flowchart LR
  subgraph Current["Current wiring"]
    KICK["Kick / RunOnce<br/>(unbounded goroutines)"] --> REFRESH["refreshWithTimeout<br/>(30s syncTimeout)"]
    PRE["RunPrefill<br/>(4-worker mixed pool)"] --> REFRESH
    REFRESH --> IC["ingestClient (10s)<br/>archive.Transport"]
    REFRESH --> BC["bulkClient (10s)<br/>timingRoundTripper"]
    IC --> ESPN["ESPN"]
    IC --> METEO["Open-Meteo"]
    IC --> ODDS["Parlay + Odds API"]
    BC --> NFL["nflverse CSVs"]
  end
```

Invariants to preserve:

- Metered odds calls (`odds:lines`, `odds:props:*`, `odds:*:enrich:*`) must never retry automatically.
- `archive.Transport` must continue archiving every 2xx response under `archive.WithKey` without archiving failed
  attempts.
- `sandbox` uses its own replay `http.Client` in `cmd/server/sandbox.go` and must not incur real-time pacing sleeps or
  alter request URLs.
- `Service.Shutdown(ctx)` shares an 8-second budget inside Cloud Run's 10-second kill window; no retry or pacing sleep
  may outlive `s.stopCtx`.

## Approach

### 1. Shared transient retry transport (`internal/ingest/retry`)

Add a small, standalone `internal/ingest/retry` package providing `Transport`, an `http.RoundTripper` that wraps a base
transport for free/unmetered `GET` clients.

Why a `RoundTripper` with per-attempt `context.WithTimeout` (instead of retrying around `http.Client.Do` with
`http.Client.Timeout` set): Go's `http.Client.Timeout` cancels the request context once for the entire `Do` call,
preventing a second attempt after an attempt timeout. Setting `http.Client.Timeout = 0` on retrying clients and bounding
each attempt inside `retry.Transport` lets a single slow attempt time out and retry while still honoring the caller's
source deadline (`syncTimeout` / `bulkSyncTimeout`) and `Shutdown` cancellation.

```mermaid
flowchart LR
  subgraph Retrying["Free clients (Timeout: 0)"]
    ESPN["espn.Client"] --> FREE["freeIngestClient"]
    METEO["weather.Client"] --> FREE
    FREE --> R1["retry.Transport<br/>(10s attempt, max 2 retries)"]
    R1 --> ARCH["archive.Transport"]
    ARCH --> BASE1["http.DefaultTransport"]

    NFL["nflverse.Client"] --> BULK["bulkClient"]
    BULK --> R2["retry.Transport<br/>(45s attempt, max 2 retries)"]
    R2 --> TIME["timingRoundTripper"]
    TIME --> BASE2["http.DefaultTransport"]
  end

  subgraph NonRetrying["Metered clients (unchanged)"]
    ODDS["odds.Client<br/>(Parlay + The Odds API)"] --> ODDS_C["ingestClient (Timeout: 10s)"]
    ODDS_C --> ARCH2["archive.Transport"]
    ARCH2 --> BASE3["http.DefaultTransport"]
  end
```

Key mechanics of `retry.Transport`:

- **Config:** `AttemptTimeout`, `MaxRetries` (default 2 = 3 total attempts), `BaseBackoff` (default 250ms), `MaxBackoff`
  (default 3s), plus optional `Sleep` and `Now` hooks for deterministic tests.
- **Eligibility:** Only retries `http.MethodGet` requests with `req.Body == nil` (or `http.NoBody`). Any other method or
  non-empty body passes straight through once.
- **Streaming body lifetime:** When `AttemptTimeout > 0`, derive
  `attemptCtx, cancel := context.WithTimeout(req.Context(), cfg.AttemptTimeout)` and clone `req.Clone(attemptCtx)`. On a
  returned response (non-retriable status or final attempt), wrap `resp.Body` in a `cancelOnCloseReadCloser` that calls
  `cancel()` on `Close()`. That keeps `nflverse`'s streaming CSV reads inside the 45-second per-attempt deadline without
  canceling the body before the caller reads it.
- **Retriable outcomes:**
  - HTTP status `429`, `500`, `502`, `503`, `504`: drain up to a small cap and close `resp.Body`, call `cancel()`, and
    retry if attempts remain.
  - Transport error when `req.Context().Err() == nil` (includes `attemptCtx` deadline exceeded, connection resets,
    temporary DNS/dial errors): call `cancel()`, and retry if attempts remain.
  - Parent context canceled or deadline exceeded (`req.Context().Err() != nil`): abort immediately with zero sleep.
- **Backoff & `Retry-After`:** Exponential backoff (`BaseBackoff << attempt`, capped at `MaxBackoff`, with small bounded
  jitter or deterministic cap). On `429` or `503`, parse `Retry-After` (delta-seconds or RFC1123 HTTP-date); if valid
  and positive, wait `min(retryAfter, MaxBackoff)`. Never sleep longer than the remaining deadline on `req.Context()`
  (if `Retry-After` exceeds the remaining parent deadline, fail immediately instead of burning the deadline asleep).
- **Archive & log ordering:** Placing `retry.Transport` outside `archive.Transport` (and `timingRoundTripper`) means
  each attempt is logged with its real status/duration for observability, while `archive.Transport` only saves the final
  2xx response.

```mermaid
stateDiagram-v2
  [*] --> Attempt: GET with empty body
  Attempt --> ReturnOK: 2xx / 3xx / 4xx (not 429)
  Attempt --> Abort: parent ctx done
  Attempt --> CheckBudget: 429 / 5xx / net or attempt timeout
  CheckBudget --> ReturnLast: retries exhausted or delay > parent deadline
  CheckBudget --> Sleep: compute backoff / Retry-After (<= MaxBackoff)
  Sleep --> Abort: parent ctx done
  Sleep --> Attempt: wake
  ReturnOK --> [*]
  ReturnLast --> [*]
  Abort --> [*]
```

### 2. Three-lane bounded refresh scheduler (`internal/refresh`)

Extend `source` in `internal/refresh/refresh.go` with two optional fields:

```go
type sourceLane int

const (
	laneFast sourceLane = iota
	laneWeather
	laneBulk
)

type source struct {
	key     string
	lane    sourceLane
	timeout time.Duration // 0 uses syncTimeout (30s)
	due     func(context.Context, db.SyncState) (bool, error)
	run     func(context.Context) (bool, error)
}
```

Lane assignments and constants:

- `fastSourceConcurrency = 4`: shared fast worker pool size (replaces unbounded fan-out in `Kick` and `RunOnce`, and
  matches `prefillConcurrency` in `RunPrefill`). Covers ESPN summaries, rosters, gamelogs, `grade`, and `odds:lines` in
  `RunOnce`.
- `laneWeather` (`weatherSource`): single serialized worker with `defaultWeatherPace = 250 * time.Millisecond`
  (overridable via `Deps.WeatherPace`, with negative or explicit zero-disable option for sandbox/tests so sandbox stays
  instant).
  - **Skip-aware pacing:** `refreshWithTimeout` returns `(ran bool, err error)` (or an internal
    `refreshWithTimeoutReport`) where `ran` is true only when the source passed `paused`/`shouldRun` and actually
    invoked `s.flight.Do` (and executed `src.run`). The weather worker sleeps `weatherPace` only *after* a source with
    `ran == true` when another weather source remains, selecting on `ctx.Done()` and `s.stopCtx.Done()`. Indoor, >48h,
    or fresh games skip with 0ms delay.
- `laneBulk` (`nflverseSource`): isolated single goroutine with `bulkSyncTimeout = 90 * time.Second`. Never consumes a
  slot in `laneFast`, and fast sources never wait on `nflverse` to start. Fits comfortably inside `RunPrefill`'s
  2-minute timeout (`prefillKickTimeout` / `prefillTimeout`) and Cloud Scheduler's 3-minute ceiling.

```mermaid
flowchart TD
  ENTRY["Kick / RunPrefill / RunOnce"] --> SCORE["1. espn:scoreboard (sequential)"]
  SCORE --> SPLIT["2. runScheduledSources(ctx, now, sources)"]
  SPLIT --> FAST["laneFast<br/>(4 workers, 30s timeout)"]
  SPLIT --> WEATHER["laneWeather<br/>(1 worker, 250ms gap after executed fetch, 30s timeout)"]
  SPLIT --> BULK["laneBulk<br/>(1 worker, 90s timeout)"]
  FAST --> JOIN["WaitGroup join"]
  WEATHER --> JOIN
  BULK --> JOIN
  JOIN --> EVAL["3. refreshEvalSnapshot (Kick / RunOnce)<br/>or prefillProps (RunPrefill)"]
```

Timeout and lifecycle details:

- `refreshWithTimeout` uses `timeout := src.timeout; if timeout <= 0 { timeout = syncTimeout }`.
- `Kick`, `RunPrefill`, and `RunOnce` all call `s.runScheduledSources(ctx, now, sources)` instead of unbounded loops or
  the mixed `runBoundedSources`.
- `prefillProps` keeps its existing 4-worker pool for Parlay API props (unchanged).
- `Kick` still runs `refreshEvalSnapshot` after `runScheduledSources` returns, so a fresh `nflverse` sync updates the
  eval snapshot in the same pass while warm passes skip `laneBulk` in <1ms.
- `cmd/server/sandbox.go` sets `WeatherPace` disabled (no sleep) so sandbox bootstrap and stage transitions stay
  instant.

## Verification

- **Unit & race suite:** `go test -race ./internal/ingest/retry/... ./internal/refresh/... ./cmd/server/...` and
  `golangci-lint run ./...`.
- **Retry transport edge cases (`internal/ingest/retry`):**
  - Retries `429` (honoring delta-seconds and HTTP-date `Retry-After`, capped at `MaxBackoff`), `500`/`502`/`503`/`504`,
    and per-attempt timeouts; succeeds on retry and returns final 2xx body.
  - Does not retry `400`/`401`/`403`/`404`, non-`GET` methods, or requests with a body.
  - Stops immediately without sleeping when parent context is canceled (simulating `Shutdown`) or when `Retry-After`
    exceeds the remaining parent deadline.
  - Cancels attempt context on `resp.Body.Close()` without canceling prematurely while streaming a response body.
- **Server client wiring (`cmd/server`):**
  - Verify `espn` and `weather` use the retrying `freeIngestClient` (with `archive.Transport` still recording only 2xx
    responses), `nflverse` uses `bulkClient` with `bulkIngestTimeout = 45s` + retry, and `odds` (Parlay API and The Odds
    API) uses the non-retrying `ingestClient` (`Timeout = 10s`, zero retries on `500`/`429`).
- **Three-lane refresh scheduler (`internal/refresh`):**
  - High-volume `Kick` and `RunOnce` (e.g., 20+ fast sources + 8 outdoor weather sources + 1 slow `nflverse`) assert max
    concurrent fast sources `<= 4`, max concurrent weather sources `== 1` with pacing gap only between executed fetches
    (0 sleeps for indoor/fresh games), and `nflverse` running in parallel without blocking fast sources.
  - `nflverse` source exceeding 30s (e.g., simulated slow sync with shortened test timeouts) succeeds under
    `bulkSyncTimeout` while fast sources remain capped at `syncTimeout`.
  - `Shutdown` during an active weather pace sleep or retry backoff cancels immediately and drains within the shutdown
    deadline without logging failure backoff.

## Risks

- **Longer cold-start wall-clock time under Cloud Run CPU throttling:** Serializing 12 outdoor weather fetches (~3–4s)
  and adding up to 2 short retries (250ms + 500ms) keeps normal cold-start passes short while the browser is still
  loading page assets and opening SSE. If an upstream stays completely down, capped retries (<=3s) + 30s source timeout
  still fail soft into 5-minute backoff. We would notice regressions via `third party request` duration logs and
  `Parlay Club — Refresh failures` alerts.
- **Retry loop accidentally applied to metered odds calls:** Guarded by separate `ingestClient` (non-retrying) vs.
  `freeIngestClient` (retrying) construction in `cmd/server/main.go` and an explicit unit test asserting zero retries on
  odds clients.
- **Streaming body timer leak in `retry.Transport`:** Guarded by wrapping `resp.Body` with `cancelOnCloseReadCloser` and
  covering body-close cancellation in unit tests.
- **Sandbox test slowdown from weather pacing:** Guarded by disabling weather pace in `cmd/server/sandbox.go` and
  defaulting `WeatherPace` cleanly in tests.

## TODO

### Phase 1: Transient HTTP retry transport for free ingest clients

Complexity: medium (Requires careful per-attempt context timeout handling for streaming response bodies, `Retry-After`
parsing, and shutdown-safe cancellation across `http.RoundTripper` layers.)

Risk: medium (Sits on the production HTTP path for all free upstream fetches; a bug could leak timers/bodies or
accidentally retry metered odds calls, though `httptest` unit tests cover every status, timeout, and wiring path.)

- [x] Add `internal/ingest/retry` with `Transport` and `Config` (idempotent `GET`-only retries on `429`/`5xx`/transient
      network and per-attempt timeouts, `Retry-After` delta-seconds and HTTP-date support capped at `MaxBackoff` and
      remaining parent deadline, `cancelOnCloseReadCloser` for streaming bodies, and immediate abort on parent context
      cancellation) with unit tests covering all retry, backoff, streaming, and cancellation paths.
- [x] Wire `freeIngestClient` (`retry.Transport` over `archive.Transport`, 10s per-attempt timeout) for `espn` and
      `weather`, update `newBulkClient` (`retry.Transport` over `timingRoundTripper`, 45s `bulkIngestTimeout`) for
      `nflverse`, and keep metered `odds` clients on the non-retrying `ingestClient` in `cmd/server/main.go`, updating
      `cmd/server/main_test.go` to verify retry isolation and timeouts.

### Phase 2: Three-lane bounded refresh scheduler and docs

Complexity: medium (Coordinates three concurrent lanes—bounded fast pool, serialized paced weather queue, and isolated
bulk lane—across `Kick`, `RunPrefill`, and `RunOnce` while preserving single-flight deduplication, failure backoff, and
`Shutdown` drain.)

Risk: medium (Modifies the core background refresh runner; a deadlock, uncanceled sleep, or missed `WaitGroup` could
stall syncs or exceed Cloud Run's 8-second shutdown budget, though unit, `-race`, and shutdown tests verify concurrency,
pacing, and drain behavior.)

- [x] Add `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`) and per-source `timeout` to `source` in
      `internal/refresh`, assign `weatherSource` to `laneWeather` and `nflverseSource` to `laneBulk` with
      `bulkSyncTimeout` (90s), replace unbounded loops in `Kick`/`RunOnce` and mixed pooling in `RunPrefill` with
      `runScheduledSources` (4-worker fast pool, serialized weather worker with skip-aware `weatherPace`, isolated bulk
      lane), disable weather pace in `cmd/server/sandbox.go`, and add unit tests for concurrency caps, skip-aware
      weather pacing, bulk timeout isolation, and shutdown cancellation.
- [x] Update `docs/concepts/data-refresh.md` to document the three-lane scheduler (`Kick`, `RunPrefill`, `RunOnce`),
      Open-Meteo pacing, `nflverse`'s 90s bulk source timeout / 45s per-attempt HTTP timeout, and free-source transient
      retry rules (explicitly excluding metered odds calls).

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
