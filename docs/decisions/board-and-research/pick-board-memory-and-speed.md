---
id: adr-pick-board-memory-and-speed
title: Fix pick board prop-tab lag and Cloud Run memory spikes
type: decision
summary: Fix pick board prop-tab lag and Cloud Run memory spikes
area: board-and-research
touched:
    - Dockerfile
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/db/migrations
    - internal/eval
    - internal/oddsync
    - internal/refresh
    - internal/web
related:
    - data-refresh
    - routes
    - schema
    - slips
closed: "2026-12-29"
---

# Fix pick board prop-tab lag and Cloud Run memory spikes

## Context

During Week 16 play on December 28, switching prop categories on the pick board felt sluggish and the single Cloud Run
instance (`1 vCPU`, `1 GiB`) hit both a sustained memory alert (`>70%` for 20 minutes) and an out-of-memory kill.

Production logs and metrics from that window point to four causes stacking on top of each other:

1. **Unbounded Go heap beside tmpfs and Litestream.** The database replica is 108 MB and lives on Cloud Run's in-memory
   filesystem, sharing the 1 GiB limit with SQLite WAL files, Litestream compaction, and the Go server. With no Go
   memory limit set, season stats syncs and large odds reads pushed memory to 76.5% at 21:57 UTC and triggered an OOM
   kill with eleven 503 responses at 22:57 UTC.
2. **Stale odds accumulation and full-slice copies.** Storing alternate lines by line key leaves superseded rows behind
   across syncs until settled-week pruning, bloating one week to ~65,800 rows (`550 ms` to `5.8 s` per read). The
   in-memory week odds cache also clones the entire slice on every hit, churning tens of megabytes per request.
3. **Full-game rebuilds on every prop category switch.** Even without background contention, switching prop tabs took
   `127–608 ms` on the server (`367–536 ms` client swap-paint) because every tap bypassed the cache, loaded the whole
   week's odds inside signal loading, rebuilt sharp benchmarks and Price tag scores from scratch for all primary and
   alternate rows, queried nflverse signals twice, and recomputed game highlights.
4. **A 111-second market eval rebuild starving interactive traffic.** After games went final, a background refresh
   rebuilt the season-wide eval snapshot in memory, pegging the single vCPU for 111 seconds. During that window, tapping
   a prop category hit a 429 abort and then an `18.6 s` wait.

## Goals and non-goals

**Why now:** Every player on game day hits the pick board, and memory pressure already caused OOM restarts and 429s with
just a few active users.

**Goals:**

- Keep container memory comfortably below the 70% alert threshold during cold starts, nflverse syncs, and odds
  refreshes, with zero OOM kills.
- Keep stored odds per week limited to current quotes so week reads stay fast and small.
- Serve warm prop category, team, group, and sort switches on the pick board in tens of milliseconds without recomputing
  sharp benchmarks, Price tag scores, or highlights when odds have not changed.
- Keep market eval snapshot rebuilds from saturating memory or the single vCPU during interactive traffic.

**Non-goals:**

- Scaling past one Cloud Run instance or introducing external caches like Redis.
- Changing sportsbook API credit floors, refresh cadences, or the grading rubric.
- Redesigning the pick board's layout or moving category filtering to client-side JavaScript.

## Decision

Prune superseded odds rows on write, eliminate full-slice cache copies, set a Go memory limit below the tmpfs and
Litestream headroom, cache versioned per-game board rows and analyzer signals across prop-tab switches, and bound market
eval memory and CPU during background refreshes.

**Before:**

```mermaid
flowchart LR
  Tap["Prop tab tap"] --> GameLoad["Uncached game load"]
  GameLoad --> WeekScan["Scan 65k odds rows + clone slice"]
  WeekScan --> Rebuild["Recompute sharp, quotes, scores, highlights"]
  Bg["Background refresh"] --> Eval["Full-season eval in RAM (111s)"]
  Eval --> OOM["1 vCPU pegged / >1 GiB OOM"]
```

**After:**

```mermaid
flowchart LR
  Tap["Prop tab tap"] --> Cache["Versioned per-game board + signal cache"]
  Cache --> Filter["Filter and sort cached rows"]
  Upsert["Odds upsert"] --> Prune["Prune superseded rows per game bucket"]
  Bg["Background refresh"] --> Bounded["Bounded, paced eval outside cold syncs"]
  Runtime["Go runtime (GOMEMLIMIT)"] --> Headroom["Stays below 70% beside tmpfs + Litestream"]
```

Bumping the Cloud Run container to 2 GiB / 2 vCPU was the obvious alternative, but it increases monthly cost while
leaving the 65k-row scan, 65k-row slice clones, per-tap benchmark recomputation, and 111-second eval stall in place.
Fixing the root causes keeps the single-instance free-tier footprint intact and cuts tab-switch latency directly.

Complexity is high because cache invalidation, read-only slice ownership, single-game versus multi-game signal scoping,
and incremental eval memory bounds must hold together across storage, board, analyzer, eval, and refresh without subtle
staleness or data races. Risk is medium because pruning odds and skipping slice copies touch hot storage paths, though
unit, race, and benchmark tests verify exact row visibility and concurrency safety.

## Overview

### Before

```mermaid
flowchart LR
  Tap["Prop tab tap"] --> Load["Uncached LoadGame"]
  Load --> Scan["Week-wide OddsForWeek scan + slice clone"]
  Scan --> Rebuild["Recompute sharp, quotes, scores, highlights + 2nd signal query"]
  Upsert["Odds upsert"] --> Bloat["Superseded alt-line rows accumulate"]
  Bg["Background refresh"] --> Overlap["sync_nflverse + full-season eval with sharp maps in RAM"]
  Overlap --> OOM["1 vCPU pegged / OOM kill on 1 GiB container"]
```

### After

```mermaid
flowchart LR
  Tap["Prop tab tap"] --> Cache["Versioned per-game board + signal cache"]
  Cache --> Overlay["Shallow-copy rows, overlay viewer picks, skip highlights on narrowed tabs"]
  Sync["Full-bucket odds sync"] --> Prune["Prune superseded rows per (game_id, is_prop) bucket"]
  WeekRead["OddsForWeek cache hit"] --> ZeroCopy["Return shared read-only slice"]
  Bg["Background refresh"] --> Bounded["Trimmed, ctx-bounded, yielded eval deferred when sync_nflverse ran"]
  Runtime["Go runtime (GOMEMLIMIT=700MiB)"] --> Headroom["Leaves headroom for tmpfs SQLite + Litestream"]
```

## Consequences

- **Easier:** Keeping the single `1 vCPU / 1 GiB` Cloud Run instance below the 70% memory alert threshold during cold starts, nflverse syncs, and odds refreshes without OOM kills.
- **Easier:** Serving warm pick-board category, team, group, and sort switches in single-digit milliseconds with zero odds SQL queries, no sharp-benchmark rebuilds, and no duplicate signal lookups.
- **Easier:** Keeping SQLite `odds` and `eval_game_cache` footprints bounded now that full-bucket syncs prune superseded rows and cached eval games drop decoded sharp/quote maps.
- **Harder:** Maintaining `Store.OddsForWeek` callers, because the cached slice is now shared and read-only; sorting or mutating it in place introduces a data race.
- **Harder:** Keeping odds pruning safe, because only full-bucket syncs may call `PruneSupersededOdds`; calling it from a partial-market enrichment would delete untouched sibling markets in the same `(game_id, is_prop)` bucket.
- **Harder:** Reasoning about eval snapshot freshness after cold starts, because `RunKick` defers `eval:snapshot` whenever `sync_nflverse` ran in the same pass (including failed game-day pre-fill fallthroughs), pushing the eval rebuild to the next refresh pass.
- **Revisit:** `GOMEMLIMIT=700MiB` and the 64-entry / 5-minute TTL bounds on `gameBoardCache` if `/data/parlay.db` grows significantly on tmpfs or the Cloud Run container sizing changes.
- **Revisit:** The narrow ungraded-slate fallback in `gradeSampledParlay` once synthetic eval test fixtures supply pre-graded legs directly.

## Alternatives considered

- **Upgrading Cloud Run to `2 GiB / 2 vCPU`:** Rejected because it increases monthly cost while leaving the 65k-row week scan, full-slice copies, per-tap benchmark rebuilds, and 111-second eval stall in place.
- **Client-side JavaScript category filtering:** Rejected because it breaks the HTMX partial-swap contract and increases payload size on phone browsers.
- **External cache (such as Redis) or multiple instances:** Rejected to keep the single-instance free-tier SQLite architecture intact.
- **Pruning superseded odds inside `UpsertOdds`:** Rejected because partial-market lock-time enrichments (`EnrichWeekLines`, `EnrichGameProps`) only fetch a subset of markets and would wipe untouched sibling markets in the same bucket; pruning is instead explicit on full-bucket syncs.
- **Bumping eval `SnapshotVersion` past `v2` after removing sharp/quote maps:** Rejected because `encoding/json` ignores unknown keys in older `eval_game_cache` rows, avoiding an unnecessary full-season cache rebuild.
- **Removing `OddsForWeek` reuse from `loadGamesOdds` for all callers:** Rejected because multi-game callers still benefit from the zero-copy week cache; `LoadGame` instead passes preloaded game odds and opts into `SkipWeekCache` when fetching fewer than 4 cross-game slip legs.

## Implementation notes

- **Pre-fill fallthrough isolation:** The initial design only tracked `sync_nflverse` on the normal `RunKick` path, missing a failed game-day pre-fill that already ran `nflverse` before falling through. `RunKick` now preserves `nflverseRan` across pre-fill fallthroughs so `sync_nflverse` and `eval:snapshot` memory peaks never overlap.
- **Game metadata invalidation on `gameBoardCache`:** Keying only on `OddsVersion` and a 5-minute TTL missed game `Status` or `UpdatedAt` changes without an odds write (including `GameID`-only lookups). Cache hits verify `Status` and `UpdatedAt`, and `set` replaces stale entries even at the same timestamp.
- **Read-only `OddsForWeek` contract:** Removing `slices.Clone` from `oddsCache.get` eliminates per-request allocation churn, while `oddsCache.set` still clones on write. All current callers were audited as read-only; future callers must preserve this contract.
- **Shared prop-bucket predicate:** `Store.PruneSupersededOdds` derives its SQL prop-market predicate from `market.All()` so its `(game_id, is_prop)` boundary stays identical to `db.IsPropRow` and `db.CurrentOdds`.
- **Single-deadline eval rebuilds and ungraded fallback:** `SnapshotCache.RefreshIfStale` bounds both slate replay and `EvaluateSlateWithContext` under one deadline and scopes the slate for GC before JSON marshaling. `EvaluateSlate` uses precomputed leg hold and exported `analyzer.ParlayLetter`, keeping a narrow fallback to `analyzer.GradeLeg` only for ungraded synthetic test slates that still carry sharp/quote maps.
- **Narrowed prop-tab highlights:** `buildPickDetail` computes `gameHighlightsView` only on the `All` overview (`cat == ""`), skipping redundant highlight work on narrowed category tabs while leaving `/slips/{id}/highlights` unchanged.

## Follow-ups

None.
