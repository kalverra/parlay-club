---
id: adr-eval-snapshot-contention
title: Bound eval snapshot refresh so background replay does not stall page loads
type: decision
summary: Bound eval snapshot refresh so background replay does not stall page loads
area: evals
touched:
    - cmd/server
    - internal/db
    - internal/eval
    - internal/refresh
related:
    - data-refresh
closed: "2026-12-14"
---

# Bound eval snapshot refresh so background replay does not stall page loads

## Context

At `14:38:55Z` (9:38 AM ET) on Sunday, the background `eval snapshot refreshed` run took **26,506 ms (26.5 seconds)**
while a user was actively building picks on `/slips/29/pick`. During that window (`14:38:26Z–14:41:10Z`),
**11 incoming requests were aborted** (`waiting too long for an available instance`), and pick endpoints spiked to
2.3s–3.2s (`/pick/results` 3,230 ms, `/pick/players/...` 3,195 ms).

Two things caused that stall on our single 1-vCPU Cloud Run instance:

- **Spurious invalidation on Sunday morning:** The eval watermark tracks the latest nflverse sync timestamp, even though
  market eval replay only reads player name aliases from nflverse. When Sunday morning's nflverse sync landed with no
  new finished games and no new aliases, it still forced a full-archive rebuild right as friends opened the pick board.
- **Unyielding replay inside the page-load kick:** Background eval refresh runs synchronously at the end of a page-load
  refresh pass and loops through every archived final game without checking cancellation or yielding between games. That
  holds CPU and SQLite read-pool connections for 26+ seconds and delays post-pass reminder syncing.

## Goals and non-goals

- **Why now:** Spurious full-archive eval rebuilds fire during Sunday morning pick building and starve live user
  requests on the single Cloud Run instance.
- **Goals:**
  - Trigger eval snapshot rebuilds only when inputs that market eval actually reads change (settled games, final
    boxscores, or player-alias rows—not every nflverse sync timestamp).
  - Run background eval snapshot refresh asynchronously off the synchronous refresh-kick path, with singleflight
    deduplication and clean shutdown cancellation.
  - Check context cancellation and pace between games during archive replay so HTTP handlers and SQLite reads stay
    responsive whenever a real rebuild runs.
- **Non-goals:** Removing eval snapshot caching, changing Process vs. Outcome or Market Eval grading rules, or moving
  evals to a second Cloud Run instance or scheduled job.

## Decision

Scope the eval watermark's nflverse component to player-alias changes instead of sync timestamps, run background eval
refresh asynchronously off the synchronous refresh-kick path, and pace archive replay between games with cancellation
checks.

**Before:**

```mermaid
flowchart LR
  KICK["Page-load refresh kick"] -->|"nflverse timestamp changed"| EVAL["Sync full-archive replay (26.5s, unyielding)"]
  EVAL -->|"CPU + read pool contention"| USER["User Pick Requests"]
  USER -->|"11 requests"| ABORT["Aborted (instance busy)"]
```

**After:**

```mermaid
flowchart LR
  KICK["Page-load refresh kick"] -->|"only when settled games, boxscores, or aliases change"| ASYNC["Async paced eval refresh"]
  ASYNC -->|"yield + ctx check per game"| SNAP["Single-row snapshot upsert"]
  USER["User Pick Requests"] -->|"unblocked"| DB[("SQLite Read Pool")]
```

We chose fixing the watermark plus asynchronous, paced replay over moving evals to a separate Cloud Run job or disabling
snapshot caching. A separate job would violate the single-instance SQLite writer model, and disabling the cache would
push 26-second replay latency onto Market Eval page loads.

Complexity is `medium` because it coordinates watermark invalidation, paced replay cancellation, and asynchronous
refresh lifecycle without breaking shutdown or cache consistency. Risk is `medium` because a bad watermark could leave
the Market Eval cache stale or miss a real settled-game update, though unit tests cover watermark transitions,
cancellation, and concurrent refresh coalescing.

## Overview

```mermaid
flowchart LR
  KICK["Page-load refresh kick"] -->|"async + coalesced (evalRunning)"| TRIG["triggerEvalSnapshot"]
  TRIG -->|"only when final games, boxscores, or aliases change"| REPLAY["LoadMarketSlate (15ms game pace + ctx checks)"]
  REPLAY -->|"1 row"| SNAP["UpsertEvalSnapshot"]
  USER["User Pick Requests"] -->|"unblocked"| DB[("SQLite Read Pool")]
```

## Consequences

- **Easier:** Live HTTP and pick requests stay responsive during Sunday morning traffic because no-op nflverse syncs no longer invalidate the snapshot, and real rebuilds run asynchronously with per-game pacing.
- **Easier:** Shutdown cancels and drains in-flight eval rebuilds cleanly through `stopCtx` and `WaitGroup` synchronization under `stopMu`.
- **Harder:** Real full-archive rebuilds take slightly longer in wall-clock time (~3 seconds extra across ~200 final games at 15 ms per game) and can pause on Cloud Run if all requests finish and CPU throttles mid-replay.
- **Revisit:** Revisit full-archive replay if the season archive grows large enough that paced rebuilds approach the 45-second `evalSnapshotTimeout`.

## Alternatives considered

- **Separate Cloud Run instance or scheduled job:** Rejected because SQLite and the SSE hub rely on a single-instance writer model.
- **Disable eval snapshot caching:** Rejected because it would move 26-second archive replay latency onto Market Eval page loads.
- **Per-game evaluated-leg cache table in SQLite:** Rejected because it adds schema migrations, invalidation complexity, and Litestream write volume for rebuilds that only happen when games settle or aliases change.
- **Stub `eval.SnapshotCache.loadSlate` in `refresh` tests:** Rejected during implementation because `loadSlate` is unexported in `package eval`; a package-internal `refreshEval` hook on `refresh.Service` was used instead.

## Implementation notes

- `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` needed updating alongside `EvalWatermark` because it previously asserted that any `nflverse:season:*` sync invalidated the snapshot even with no player-alias changes.
- `EvalWatermark` fingerprints `nflverse_player_aliases` by `COUNT(*)` and `MAX(espn_id || ':' || norm_name)`. A same-count swap that deletes one alias and inserts a lexicographically smaller one in a single sync would leave the watermark unchanged, though aliases are additive in practice.
- Changing the watermark format (`nflverse=` to `aliases=`) triggers one async rebuild on the first page load after deploy.
- On Cloud Run, CPU throttling after HTTP responses finish can pause an async eval rebuild until the next request or SSE ping wakes the instance.

## Follow-ups

None.
