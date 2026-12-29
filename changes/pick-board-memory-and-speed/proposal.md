---
slug: pick-board-memory-and-speed
status: implementing
created: "2026-12-28"
area: board-and-research
complexity: high
risk: medium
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
