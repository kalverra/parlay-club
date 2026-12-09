# Close-out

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
