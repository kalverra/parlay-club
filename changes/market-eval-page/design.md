# Design: Market-wide eval page and calibration charts

## Key decisions

- **Approach:** Extend `internal/eval` with deterministic seeded 2–6 leg synthetic parlay sampling (`A`–`F`), persist
  the full `eval.Report` JSON in a single-row SQLite `eval_snapshots` table backed by an in-memory `eval.SnapshotCache`,
  refresh it off the request path inside `refresh.Service.kick` whenever the settled-data watermark or eval version
  changes, and render it on an authenticated `GET /docs/market-eval` page with pure server-rendered inline SVG charts.
  We ruled out exhaustive parlay enumeration (millions to billions of overlapping combos per week), offline-only
  pre-push snapshots (go stale every Sunday and require deploys), memory-only caching (rescans the archive on Cloud Run
  cold starts), and synchronous lazy compute on HTTP requests (risks latency spikes during traffic).
- **Touches:** `internal/eval`, `cmd/eval`, `internal/db` (migration `0030_eval_snapshots.sql` + watermark/snapshot
  queries), `internal/refresh`, `internal/sandbox`, `cmd/server`, `internal/web`, `web/templates`, and living docs
  (`docs/reference/schema.md`, `docs/reference/routes.md`, `docs/concepts/data-refresh.md`, `docs/concepts/docs-hub.md`,
  `docs/concepts/record-book.md`). Live slip creation, grading math, external API budgets, Record Book group-scoping
  queries, and the retired `301` redirects on `/docs/evals` and `/analyzer/results` do not change.
- **Done when:** Visiting `GET /docs/market-eval` while signed in renders phone-first SVG calibration, Price tag, and
  `A`–`F` Parlay grade charts plus linter lift tables from the cached snapshot with zero archive scans on the request
  path; advancing a game to `FINAL` or updating weekly stats refreshes the snapshot in background `Kick()`; cold-booting
  the server serves the persisted SQLite snapshot immediately; and subtle `?from=` links from Record Book, Profile, and
  the Grading guide round-trip cleanly via `← Back`.

## Context

`internal/eval` already loads leak-free pre-kickoff archived odds and settled outcomes (`LoadMarketSlate`) and computes
`Report`: `Coverage`, `OverallCalibration`, `FamilyCalibrations`, `PriceTagEfficiency`, `LinterCorrelations`,
`PairDiscovery`, and `PolicyBacktests`. Today it is only invoked from `cmd/eval`.

Key codebase constraints:

- **SQLite pools (`internal/db`):** `db.Open` uses one writer connection (`SetMaxOpenConns(1)`) in WAL mode, and
  `db.NewStore` opens a separate read pool (`readConn()`) for file-backed databases. `LoadMarketSlate` queries through
  `Store` read methods, so running it in the background reads concurrently with writers; only the final 1-row snapshot
  upsert touches the writer connection and Litestream WAL.
- **Background refresh (`internal/refresh`):** `Service.Kick()` runs asynchronously on authenticated full-page loads,
  syncs free sources, and drains cleanly on `Shutdown`. No new scheduled jobs are allowed under the free-tier
  guardrails.
- **Sandbox (`internal/sandbox`):** `SUNDAY_SANDBOX=1` runs on `./data/sunday-sandbox.db` with a frozen clock;
  `POST /dev/sandbox/reset` clears disposable rows in one transaction.
- **Docs routes (`internal/web/slips.go`, `internal/web/docs.go`):** `/docs`, `/docs/glossary`, and `/docs/grading` sit
  behind `RequireUser` and share `TabDocs` plus `safeReturnPath(from)` for `← Back` links. `/docs/evals` and
  `/analyzer/results` return `301 Moved Permanently` to `/docs/grading` (browser-cached).

```mermaid
flowchart LR
  Archive[("SQLite: games, api_responses, sync_state")] --> Loader["eval.LoadMarketSlate"]
  Loader --> Engine["eval.EvaluateSlate"]
  Engine --> CLI["cmd/eval (offline only)"]
  Web["internal/web"] --> Record["GET /record (group replay only)"]
  Web --> Docs["GET /docs/grading (rules only)"]
  Web -. "301 -> /docs/grading" .-> Legacy["/docs/evals, /analyzer/results"]
```

## Approach

### 1. Deterministic seeded Parlay-grade evaluation (`internal/eval`)

Add `ParlayGradeSummary` and `ParlayGradeRow` to `eval.Report` (`internal/eval/types.go`) and implement
`buildParlayGradeSummary(slate MarketSlate)` in `internal/eval/parlays.go`.

- **Deterministic weekly sampling:** Group `slate.Games` by `(Season, WeekNum)` (reusing the same `weekSlate` grouping
  as `policies.go`). For each week, seed a `math/rand/v2.NewPCG(uint64(season), uint64(weekNum))` generator and draw a
  fixed sample budget per leg count `k ∈ {2, 3, 4, 5, 6}` (e.g., up to 200 cross-game parlays and 50 same-game parlays
  per `k` per week, deduplicated by sorted leg IDs).
- **Leg validity:** Reject any candidate combo that repeats a leg or pairs opposite sides of the same market/player/line
  within one game (e.g., Team A spread + Team B spread, or Over + Under on the same prop).
- **Grading and settlement:** Call `analyzer.ReviewSlip` with the week's `gamesMap` to get the slip's `ParlayGrade`
  (`A`–`F`). Skip slips with no Parlay grade. Settle active legs against `parlay.Won`/`parlay.Lost`, compute
  `parlay.Units`, and record `analyzer.TicketHoldPct`.
- **Aggregation:** Accumulate into ordered `A`–`F` rows (`Slips`, `WonSlips`, `LostSlips`, `HitPct`, `AvgPayoutDecimal`,
  `AvgTicketHoldPct`, `HoldSamples`, `UnitsPL`, `ROIPct`) plus top-level context (`WeeksEvaluated`, `UniqueGames`,
  `SampledSlips`) so overlapping-leg variance is explicit. Print the `A`–`F` table in `cmd/eval` text output as well.

### 2. SQLite + memory snapshot cache and background refresh

Add migration `0030_eval_snapshots.sql`:

```sql
CREATE TABLE eval_snapshots (
    scope_key    TEXT PRIMARY KEY,
    watermark    TEXT NOT NULL,
    version      TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    computed_at  TEXT NOT NULL
);
```

Store methods in `internal/db/eval_snapshots.go`:

- `EvalWatermark(ctx) (string, error)`: one lightweight `readConn()` query combining `COUNT(*)` and `MAX(id)` of
  `games WHERE status = 'FINAL'`, `MAX(fetched_at)` from `sync_state WHERE source LIKE 'nflverse:season:%'`, and
  `COUNT(*)` of archived `espn:summary:%` rows in `api_responses`.
- `EvalSnapshot(ctx, scopeKey) (EvalSnapshotRow, error)` and `UpsertEvalSnapshot(ctx, row) error`.
- Clear `eval_snapshots` inside `sandbox.Reset` so sandbox resets never serve pre-reset snapshots.

`eval.SnapshotCache` (`internal/eval/cache.go`):

- Defines `const SnapshotVersion = "v1"` (bump when analyzer/eval semantics or `Report` schema change) and
  `const MarketScopeKey = "market:all"`.
- Holds an in-memory `sync.RWMutex`-guarded cached `Snapshot` (`Report`, `Watermark`, `Version`, `ComputedAt`) and a
  `singleflight.Group` for refreshes.
- `Get(ctx, store) (*Snapshot, bool, error)`: returns the in-memory snapshot if present; otherwise performs a single
  primary-key lookup in `eval_snapshots`, caches it in memory if its `Version == SnapshotVersion`, and returns it. Never
  runs `LoadMarketSlate` on the HTTP request path.
- `RefreshIfStale(ctx, store, now) (bool, error)`: checks `store.EvalWatermark(ctx)` against the cached
  `(Watermark, Version)`. If equal, returns `(false, nil)` immediately. Otherwise runs inside `singleflight.Group`,
  calls `LoadMarketSlate(ctx, store, Filter{})` + `EvaluateSlate(slate)`, marshals JSON, upserts `eval_snapshots`, and
  swaps the in-memory snapshot.
- `Invalidate()`: clears the in-memory pointer (called on sandbox reset).

```mermaid
sequenceDiagram
  participant User as Browser
  participant Web as GET /docs/market-eval
  participant Cache as eval.SnapshotCache
  participant DB as SQLite (readConn / writer)
  participant Refresh as refresh.Service.kick

  User->>Web: GET /docs/market-eval
  Web->>Cache: Get(ctx, store)
  alt In memory
    Cache-->>Web: Snapshot (0 DB reads)
  else Cold start
    Cache->>DB: SELECT eval_snapshots (PK lookup)
    DB-->>Cache: JSON payload (if version matches)
    Cache-->>Web: Snapshot (or nil if none yet)
  end
  Web-->>User: Rendered HTML + inline SVG charts
  Web--)Refresh: Kick() (async, authenticated page load)
  Refresh->>Cache: RefreshIfStale(ctx, store, now)
  Cache->>DB: EvalWatermark()
  alt Watermark or Version changed
    Cache->>DB: LoadMarketSlate (readConn)
    Cache->>DB: UpsertEvalSnapshot (writer, 1 row)
  end
```

### 3. Market-wide eval page, inline SVG charts, and subtle links

- **Route:** Register `GET /docs/market-eval` in `internal/web/slips.go` inside `RequireUser` (keeping `/docs/evals` and
  `/analyzer/results` as `301` redirects to `/docs/grading`).
- **Page shell:** Set `Page.Tab = TabDocs`, pass `BackURL: safeReturnPath(r.URL.Query().Get("from"))`, and render
  `web/templates/market_eval.html`. Keep the 3-entry Docs switcher (`Overview | Glossary | Grading & Rules`) clean or
  add no clutter to top-level navigation; members reach `/docs/market-eval` through contextual deep-dive links.
- **View models and inline SVG (`internal/web/market_eval.go`):** Pure Go functions map `eval.Report` into
  `MarketEvalPage` view models with precomputed SVG coordinates (`viewBox="0 0 320 200"` for calibration, responsive
  horizontal bar SVGs for Price tag and Parlay grade ROI/hold) styled strictly with semantic theme tokens (`text-ink`,
  `stroke-accent`, `fill-positive`, `fill-danger`, `stroke-line`), `role="img"`, and `aria-label` descriptions:
  1. **Scope & coverage header:** Plain-language framing ("Full-slate archived NFL markets—no private group slips"),
     counts of final games, archived legs, weeks evaluated, and last-updated time.
  2. **Empty / warming state:** When no snapshot exists or `Coverage.SettledLegs == 0`, show an honest empty card (e.g.,
     Week 1 before games settle, or "Snapshot is building in the background—check back in a moment") instead of empty
     charts.
  3. **Hit-chance calibration:** Inline SVG calibration curve (dashed `y = x` reference line, plotted expected vs.
     actual points across non-empty 4-band buckets with `N` labels), compact table, and market-family breakdown
     (`Game Lines`, `Yardage & Receptions`, `Anytime TD`).
  4. **Price tag efficiency:** Inline SVG horizontal diverging ROI bars (`Good Price`, `Fair Price`, `Rip Off`) paired
     with average hold %, hit %, avg odds, and `N`.
  5. **Parlay grade (`A`–`F`) & policy backtests:** Inline SVG horizontal ROI/hold bars for seeded 2–6 leg synthetic
     parlays (`A`–`F`) with an explicit overlapping-leg variance note (`WeeksEvaluated`, `UniqueGames`, `SampledSlips`),
     followed by the deterministic `PolicyBacktests` summary table.
  6. **Construction linter correlations:** Red conflicts and Green stacks table with empirical vs. expected joint hit %
     and lift %.
- **Subtle cross-page links:** Add unobtrusive `?from=` links (*"See how the math held up across the NFL"*) to:
  - Record Book (`web/templates/record.html`) at the bottom of **How the grades held up**, reinforcing that the Record
    Book stays scoped to **This group**.
  - Profile (`web/templates/profile.html`) in a compact utility card.
  - Grading & Rules guide (`web/templates/docs_grading.html`) as a deep-dive link from rules to empirical results.

## Verification

- Run `go test ./...` and `golangci-lint run` (plus `good-vibes docs lint`) after each phase.
- **Synthetic parlay determinism:** Unit tests verify `EvaluateSlate` produces identical `ParlayGradeSummary` rows
  across repeated runs, excludes opposing-side combos, and groups settled 2–6 leg builds accurately by `A`–`F` grade.
- **Cache lifecycle & invalidation:** Integration tests verify cold-start SQLite reload, warm in-memory hits with zero
  recomputation, watermark change (new `FINAL` game or `nflverse` sync) triggering a rebuild, `SnapshotVersion` mismatch
  invalidating an older persisted row, `singleflight` collapsing concurrent refreshes, and `sandbox.Reset` clearing
  `eval_snapshots`.
- **HTTP & UI behavior:** Handler tests verify `GET /docs/market-eval` enforces auth, renders populated SVG charts and
  tables without touching `LoadMarketSlate`, renders the empty/warming state when no snapshot exists, preserves `← Back`
  via `safeReturnPath`, leaves `/docs/evals` and `/analyzer/results` returning `301`, and confirms Record Book, Profile,
  and Grading guide link to `/docs/market-eval?from=...`.
- **Phone-first visual check:** Inspect `/docs/market-eval` at ~375px width and desktop width in both light and dark
  semantic themes (including `SUNDAY_SANDBOX=1`) to confirm SVG labels never clip or overlap.

## Risks

- **Archive scan time as seasons grow:** `LoadMarketSlate` reads all final games' archived pre-kickoff odds. Running it
  in background `Kick()` on `readConn()` keeps live requests fast, and `RefreshIfStale` bounds it with a context timeout
  (e.g., 45s) and logs `duration_ms` so growth is visible in Cloud Run logs.
- **Corrupted or schema-drifted cached JSON:** A deploy that changes `eval.Report` could fail to unmarshal an older
  SQLite row. Keying `Get` on `Version == SnapshotVersion` and treating unmarshal errors as a cache miss (falling back
  to warming state while `Kick()` rebuilds) prevents 500s.
- **Phone-width SVG label collisions:** Dense ticks or long labels can overlap at 375px. Using fixed 4-band calibration
  points, short labels, and tabular numeric columns beside the SVG keeps charts readable even on narrow screens.

## TODO

### Phase 1: Deterministic synthetic Parlay-grade evaluation

Complexity: medium (requires seeded cross-game and same-game sampling across weekly slates, opposing-side filtering,
`ReviewSlip` integration, and CLI formatting in `internal/eval` and `cmd/eval`)

Risk: low (pure deterministic Go logic over in-memory slates with full unit test coverage and no live-path or schema
changes)

- [x] Add `ParlayGradeSummary` and `ParlayGradeRow` to `internal/eval/types.go`, implement deterministic seeded 2–6 leg
      cross-game and same-game parlay sampling and `A`–`F` `ReviewSlip` aggregation in `internal/eval/parlays.go`, wire
      it into `EvaluateSlateWithOptions` and `cmd/eval` text output, and add unit tests verifying determinism,
      opposing-side exclusion, and `A`–`F` hold/payout/ROI math.

### Phase 2: SQLite-and-memory eval snapshot cache and background refresh

Complexity: medium (coordinates SQLite migration, read-pool watermark query, single-flight snapshot cache, background
`Kick()` hook, and sandbox reset cleanup across `internal/db`, `internal/eval`, `internal/refresh`, `internal/sandbox`,
and `cmd/server`)

Risk: medium (introduces a new SQLite table and an archive-wide background read path on the single-instance server;
invalidation or shutdown bugs could serve stale data or delay exit)

- [x] Add migration `0030_eval_snapshots.sql`, `db.Store` watermark and snapshot methods (`EvalWatermark`,
      `EvalSnapshot`, `UpsertEvalSnapshot`), and `eval_snapshots` cleanup in `internal/sandbox` reset; build
      `eval.SnapshotCache` (`Get`, `RefreshIfStale`, `Invalidate`, `SnapshotVersion`, `singleflight`) with tests
      covering cold-start SQLite reload, watermark/version invalidation, and concurrent refresh deduplication; update
      `docs/reference/schema.md`.
- [x] Hook `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (guarded by watermark and bounded timeout),
      wire `eval.SnapshotCache` in `cmd/server` (production and sandbox) and `web.Dependencies`, and add integration
      tests verifying a newly `FINAL` game or `nflverse` update refreshes the snapshot once in the background without
      blocking requests; update `docs/concepts/data-refresh.md`.

### Phase 3: Market-wide eval page, inline SVG charts, and cross-page links

Complexity: medium (builds pure-Go SVG view-model geometry, responsive templates, empty/warming states, and cross-page
`?from=` navigation across `internal/web` and `web/templates`)

Risk: medium (responsive inline SVG layouts and theme-token contrast at phone width are only partially verified by
automated HTML/theme tests)

- [x] Implement `GET /docs/market-eval` (`internal/web/market_eval.go` and `web/templates/market_eval.html`) with
      phone-first inline SVG charts (Hit-chance calibration curve, Price tag ROI/hold bars, synthetic `A`–`F` Parlay
      grade ROI/hold bars), policy backtest and linter lift tables, sample-size/variance notes, and empty/warming
      states, with handler and theme tests covering auth, zero-scan warm reads, empty state, and untouched `301` legacy
      redirects.
- [x] Add subtle `?from=` links to `/docs/market-eval` from the Record Book (**How the grades held up**, keeping it
  explicitly scoped to **This group**), Profile, and Grading guide (`web/templates/record.html`,
  `web/templates/profile.html`, `web/templates/docs_grading.html`) with handler tests verifying link rendering and
  `← Back` round-trips; update `docs/concepts/docs-hub.md`, `docs/concepts/record-book.md`, and
  `docs/reference/routes.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
