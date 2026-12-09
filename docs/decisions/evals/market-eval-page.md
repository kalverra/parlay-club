---
id: adr-market-eval-page
title: Market-wide eval page and calibration charts
type: decision
summary: Add an authenticated Market-wide eval page backed by a server-cached calibration, price-tag, synthetic parlay-grade, and linter report, linked subtly from the Record Book, Profile, and Grading guide.
area: evals
touched:
    - cmd/eval
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/eval
    - internal/refresh
    - internal/sandbox
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - data-refresh
    - docs-hub
    - record-book
    - routes
    - sandbox-replay
    - schema
closed: "2026-12-09"
---

# Market-wide eval page and calibration charts

## Context

Today, the Record Book shows a group's own **How the grades held up** summary, while market-wide Hit-chance calibration,
Price-tag efficiency, Construction linter correlations, and policy backtests only exist in an offline CLI. Because one
friend group settles only a few dozen slips a season, members have no way in the app to see how the platform's math
holds up at NFL-slate scale—or whether `A`–`B` Parlay grades actually pay better and carry less vig than `D`–`F` builds.

Earlier eval screens (`/docs/evals` and `/analyzer/results`) were retired to `301 Moved Permanently` redirects to
`/docs/grading`, leaving no in-app place to inspect empirical results or phone-friendly charts.

```mermaid
flowchart LR
  GroupSlips["Group settled slips"] --> RecordBook["Record Book (This Group)"]
  Archive["Archived pre-kickoff odds + NFL outcomes"] --> OfflineCLI["Offline CLI only (no web UI)"]
```

## Goals and non-goals

**Why now:** Clean-slate grading and the market-wide eval engine are both in place. Surfacing cached, full-slate results
with simple phone-first charts closes the transparency loop for curious members without adding predictive complexity or
manual weekly refreshes.

**Goals:**

- Keep the Record Book's **How the grades held up** section clearly scoped to **This group**, and add a subtle link
  (such as *"See how the math held up across the NFL"*) from the Record Book, Profile, and Grading guide to a dedicated,
  authenticated **Market-wide eval** page on a fresh route that does not collide with the retired `301` paths.
- Extend the market-wide eval engine with **deterministic seeded synthetic parlays** (fixed weekly samples of 2–6 leg
  cross-game and same-game builds graded `A`–`F` through the live analyzer) alongside existing policy backtests, so
  Parlay grades can be audited on ticket hold, payout efficiency, and flat-unit ROI without combinatorial explosion.
- Render simple, phone-first inline SVG charts (Hit-chance calibration curves, Price-tag and Parlay-grade ROI/hold bars,
  and linter lift tables) with explicit sample-size and overlapping-leg variance context, plus clean empty/sparse states
  for Week 1 and sandbox mode.
- Refresh the market-wide eval snapshot automatically on the server during background refresh whenever settled games,
  weekly player stats, or analyzer/eval logic change, persisting the snapshot in SQLite and memory so page loads stay
  instant across Cloud Run cold starts without blocking live requests.
- Keep the offline CLI for local ad-hoc audits and CI fixture tests.

**Non-goals:**

- Showing other groups' private slips, wagers, or member names on the market-wide page.
- Exhaustively enumerating every possible multi-leg parlay combination (intractable at 3+ legs and dominated by
  overlapping legs).
- Redesigning or adding charts to the group Record Book in this change.
- Running full-slate archive scans synchronously on user HTTP requests.
- Adding client-side JavaScript charting libraries, ML models, +EV / Vegas-beating claims, new scheduled jobs, or
  external API calls.

## Decision

Serve an authenticated **Market-wide eval** page backed by a SQLite-and-memory cached report (including deterministic
seeded `A`–`F` synthetic parlay evaluation), refreshed automatically in background refresh when underlying data or
analyzer logic changes, and linked subtly from the Record Book, Profile, and Grading guide.

### Before

```mermaid
flowchart LR
  User["Member"] --> RecordBook["Record Book (This Group only)"]
  Archive["Archived Odds + Outcomes"] --> OfflineCLI["Offline CLI only"]
```

### After

```mermaid
flowchart LR
  User["Member"] --> RecordBook["Record Book (This Group)"]
  RecordBook -. "Subtle eval link" .-> EvalPage["Market-wide Eval Page [new]"]
  Profile["Profile & Grading Guide"] -. "Subtle eval link" .-> EvalPage
  Archive["Archived Odds + Outcomes"] --> Refresh["Background Refresh [updated]"]
  Refresh -->|"on settled games, stats, or version change"| EvalCache["SQLite + Memory Eval Snapshot [new]"]
  EvalCache --> EvalPage
  Archive --> OfflineCLI["Offline CLI (local audits) + CI fixtures"]
```

**Why server-cached via background refresh instead of offline-only or pre-push snapshots:** Keeping the runner strictly
offline (as decided earlier) means someone—or an external job with production replica credentials—must restore the
Litestream database, run the CLI, and commit/deploy or upload a fresh snapshot after every Sunday slate and mid-week
stats update. Running the read-only scan inside existing background refresh only when the data watermark (settled games
and weekly stats) or analyzer/eval version changes keeps numbers fresh automatically with zero new scheduled jobs, zero
external API calls, and no manual deploys.

**Why SQLite + memory cache instead of memory-only or synchronous lazy compute:** Persisting the small JSON snapshot in
SQLite lets the page stay instant after Cloud Run scale-to-zero cold starts (with only ~1–2 tiny writes per week to
Litestream), while computing it off the request path avoids blocking the single SQLite connection during live traffic.

**Why deterministic seeded parlay sampling instead of exhaustive combinations:** A full NFL slate has hundreds to over a
thousand canonical legs, so exhaustive 3–6 leg combinations run into millions or billions per week and mostly repeat the
same legs. A fixed, seeded weekly sample across 2–6 leg cross-game and same-game builds keeps runtime fast,
reproducible, and honest about effective sample size, while testing whether `A`–`B` grades truly carry lower ticket hold
and better payout efficiency than `D`–`F` grades.

**Why inline server-rendered SVG charts:** Pure HTML/SVG charts require zero external scripts, inherit the semantic
theme tokens, and stay legible at phone width.

`complexity: medium` fits because the work spans deterministic synthetic parlay sampling in the eval engine, watermark-
and version-keyed snapshot caching across SQLite and background refresh, and phone-first SVG rendering with cross-page
links. `risk: medium` fits because the change introduces an archive-wide read path on a single-connection SQLite
instance and new responsive SVG layouts whose visual quality at phone width is only partially covered by automated
tests.

## Overview

```mermaid
flowchart LR
  User["Member"] --> RecordBook["Record Book (This Group)"]
  RecordBook -. "?from=/record" .-> EvalPage["GET /docs/market-eval"]
  Profile["Profile & Grading Guide"] -. "?from=/me, /docs/grading" .-> EvalPage
  Archive[("SQLite Archive: games, api_responses, sync_state")] -->|"readConn() on watermark/version change"| Refresh["refresh.Service (Kick / RunOnce) + Sandbox SeedHistory"]
  Refresh -->|"45s timeout + singleflight"| EvalCache["SQLite eval_snapshots + Memory SnapshotCache"]
  EvalCache -->|"PK lookup / memory hit (0 archive scans)"| EvalPage
  Archive --> OfflineCLI["cmd/eval (local audits & CI)"]
```

## Consequences

- **Easier:** Members can inspect NFL-slate hit-chance calibration, Price tag ROI, seeded `A`–`F` Parlay grade efficiency, policy backtests, and linter lift directly on mobile without running the offline CLI or exposing private group slips.
- **Easier:** Cloud Run scale-to-zero cold starts serve the persisted `eval_snapshots` row via a single primary-key lookup instead of rescanning archived odds on live HTTP requests.
- **Harder:** Changes to analyzer grading rules or the `eval.Report` schema require bumping `SnapshotVersion` so older persisted SQLite snapshots are invalidated and rebuilt.
- **Harder:** Background `kick` now waits on a local `sync.WaitGroup` for its free-source syncs before checking the eval watermark; `Kick()` still returns immediately, while the background pass runs longer when a rebuild triggers.
- **Revisit:** `LoadMarketSlate` scans all final games' archived pre-kickoff odds on each rebuild; if multi-season archive growth approaches the 45-second refresh timeout, move to incremental per-week or season-bounded aggregation.

## Alternatives considered

- **Exhaustive multi-leg parlay enumeration:** Rejected because 3–6 leg combinations across a full NFL slate explode into millions or billions of overlapping tickets; deterministic per-week seeded sampling (up to 200 cross-game and 50 same-game parlays per leg count `2`–`6`) keeps evaluation fast and reproducible.
- **Offline-only or pre-push static snapshots:** Rejected because static snapshots go stale after every Sunday slate and mid-week `nflverse` stats update, forcing manual Litestream restores and redeploys.
- **Memory-only caching or synchronous lazy compute:** Rejected because memory-only caching rescans the archive on every Cloud Run cold start, and synchronous compute on HTTP requests risks latency spikes on SQLite's single-writer connection.
- **Client-side JavaScript charting libraries:** Rejected in favor of server-rendered inline SVGs using semantic theme tokens, avoiding external scripts and keeping phone-width layout consistent across all themes.

## Implementation notes

- **Plan deviations:**
  - `refresh.Service.kick` previously launched free sources without waiting for completion; it now waits on a local `sync.WaitGroup` before refreshing the eval snapshot so newly committed `nflverse` and `espn:summary` writes are included, and `RunOnce` also triggers the snapshot refresh.
  - Sandbox bootstrap and reset originally ran `RunOnce` before `SeedHistory`, leaving `eval_snapshots` empty until a later kick; refreshing the eval cache after `SeedHistory` ensures `/docs/market-eval` renders seeded history immediately.
  - The design referenced a separate `docs_grading` template that did not exist; the Grading & Rules link was added to the existing `analyzer_guide` template serving `/docs/grading`.
- **Limits and invariants:**
  - Background snapshot rebuilds are bounded by a 45-second timeout and coalesced with `singleflight`; on a cold database before the first background pass finishes (or after a `SnapshotVersion` bump), `/docs/market-eval` renders a warming state rather than blocking the request.
  - Synthetic parlay sampling draws within each week across 2–6 legs and excludes opposing-side combos; shared legs across sampled tickets create correlated outcomes, so sample counts (`WeeksEvaluated`, `UniqueGames`, `SampledSlips`) are shown alongside the `A`–`F` table.
  - Retired routes `/docs/evals` and `/analyzer/results` remain `301 Moved Permanently` redirects to `/docs/grading`.

## Follow-ups

- Add an automated phone-width (375px) visual check for `/docs/market-eval` across all themes if inline SVG layout regressions become a concern.
- Partition or incrementally cache `LoadMarketSlate` by season/week if multi-season archive growth pushes background snapshot rebuilds near the 45-second timeout.
