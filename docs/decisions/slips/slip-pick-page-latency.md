---
id: adr-slip-pick-page-latency
title: Eliminate redundant odds and season-wide queries on slip and pick pages
type: decision
summary: Switch analyzer signal loading to the targeted multi-player lookup and the in-memory weekly odds cache, reuse cached weekly odds for slip split-line and export views instead of per-game queries, and record `db_ms` on slip routes.
area: slips
touched:
    - internal/analyzer
    - internal/web
closed: "2026-12-14"
---

# Eliminate redundant odds and season-wide queries on slip and pick pages

## Context

During Sunday's run (Dec 13), loading slip and pick pages routinely took 1.3s to 6.3s even though Cloud Run CPU (p95 max
38.5%) and memory (p95 max 30.6%) were never saturated:

- `/slips/{id}` (123 requests): p50 1,284 ms, p95 5,325 ms, max 6,271 ms.
- `/slips/{id}/panel` (236 requests) and `/slips/{id}/share-card` (230 requests): p50 ~1,303 ms, p95 ~2,276 ms, max
  4,671 ms.
- `/slips/{id}/pick` (12 requests): p50 1,510 ms, p95 4,702 ms (`db_ms` p95 4,681 ms, `board_ms` p95 2,577 ms).
- `/slips/{id}/pick/slate`, `/pick/detail`, `/pick/results`: p50 1,435–1,675 ms, p95 2,678–3,227 ms.

Every slip, panel, share-card, and pick board render calls the analyzer signal loader, which:

- Scans **all player-week rows for the entire season** just to look up a handful of active slip or board players, even
  though a targeted multi-player query already exists in storage.
- Queries odds across every game in scope directly from SQLite (~15,000–17,500 rows on a Sunday slate), bypassing the
  in-memory weekly odds cache.

Slip handlers then re-query odds per leg game in a loop for split-line hints and export previews instead of reusing the
cached weekly odds. Under short bursts (such as 10+ concurrent `/slips/29` loads from a phone at 04:07Z), the
4-connection read pool saturates and queues even fast endpoints like `/` (normally 5 ms) up to 1.86s. In addition, slip
handlers record template `render_ms` and board `board_ms` but do not record `db_ms`, leaving the GCP dashboard blind to
database time on slip routes.

## Goals and non-goals

- **Why now:** Page loads over 1.5–5s make the phone-first slip and pick flow feel broken on game day and trigger
  request pileups on the 4-connection SQLite read pool.
- **Goals:**
  - Load only the player-week rows needed for the slip or board's active players rather than scanning the full season on
    every request.
  - Reuse the in-memory weekly odds cache across analyzer signals, split-line lookups, export previews, and pick boards
    instead of running uncached SQLite odds scans per request or per leg game.
  - Record `db_ms` on slip routes so the GCP dashboard breaks down database time alongside `render_ms`.
  - Bring uncontended `/slips/{id}`, `/panel`, `/share-card`, and `/pick` p50 under 500 ms.
- **Non-goals:** Changing Cloud Run instance count (single-instance SQLite invariant stays), redesigning analyzer
  grading rules, or adding an external cache process.

## Decision

Switch analyzer signal loading to the targeted multi-player lookup and the in-memory weekly odds cache, reuse cached
weekly odds for slip split-line and export views instead of per-game queries, and record `db_ms` on slip routes.

**Before:**

```mermaid
flowchart LR
  REQ["Slip / Pick Request"] --> SIG["Signal loader: full-season player weeks + uncached multi-game odds (17k rows)"]
  REQ --> SPLIT["Split-lines: N+1 per-game odds queries"]
  REQ --> EXP["Export preview: N+1 per-game odds queries"]
```

**After:**

```mermaid
flowchart LR
  REQ["Slip / Pick Request"] --> CACHE["In-memory weekly odds cache"]
  REQ --> PWE["Targeted player-week query (active athletes only)"]
  CACHE --> SHARED["Analyzer signals + split-lines + export + board"]
  PWE --> SHARED
  REQ --> TIMING["Record db_ms alongside render_ms"]
```

We chose targeted SQLite queries plus reusing the existing in-memory weekly odds cache over adding an external cache or
raising the SQLite read pool size alone. An external cache violates the single-instance invariant, and raising
`MaxOpenConns` alone only masks redundant 17,500-row scans.

Complexity is `medium` because the change coordinates data loading across the web, analyzer, and storage layers while
preserving identical grading, split-line, and export outputs. Risk is `medium` because touching shared signal,
split-line, export, and pick paths affects core slip and pick rendering, though existing web and analyzer test suites
catch output regressions.

## Overview

```mermaid
flowchart LR
  REQ["Slip / Pick / Export Request"] --> CACHE["In-memory weekly odds cache<br/>(OddsForWeek; fallback if weekID <= 0 or cross-week)"]
  REQ --> PWE["Targeted player-week query<br/>(active athletes only)"]
  CACHE --> SHARED["Analyzer signals + split-lines + wager prefill + export + board"]
  PWE --> SHARED
  REQ --> TIMING["PhaseTimings: db_ms (AddDBTiming) + render_ms (Ctx renderers)"]
```

## Consequences

- `Easier:` Diagnosing slip and pick latency in Cloud Run logs, because `/slips/{id}`, `/panel`, `/share-card`, and `/export` now record `db_ms` alongside `render_ms` and `board_ms`.
- `Easier:` Keeping the 4-connection SQLite read pool unblocked during burst game-day traffic, because warm requests avoid full-season player-week scans and ~15k–17.5k-row SQLite odds scans.
- `Harder:` Preserving accurate timing scopes in slip handlers, because `AddDBTiming` must wrap DB/cache reads without overlapping `board.BuildDualBook`, `export.Plan`, or template rendering, and handlers must call `renderPageCtx`/`renderPartialCtx` instead of `renderPage`/`renderPartial`.
- `Revisit:` Cross-week game lists in `loadGamesOdds` fall back to uncached `OddsForGames`; if multi-week slips become common, group or cache per `WeekID` instead.

## Alternatives considered

- **Adding an external cache process:** Rejected because it violates the single-instance Cloud Run + SQLite invariant.
- **Raising SQLite read pool `MaxOpenConns` alone:** Rejected because it only masks redundant full-season and 17,500-row scans instead of removing them.
- **Caching `OddsForGame` separately in `db.Store`:** Rejected because `OddsForWeek` already holds the same current rows in memory; filtering ~15k structs in memory takes under 1 ms without duplicating cache invalidation.

## Implementation notes

- `renderPage` and `renderPartial` pass `context.Background()` to template rendering, which dropped `render_ms` from request `PhaseTimings`; `renderSlip`, `renderPanel`, `shareCard`, and `export` were switched to `renderPageCtx`/`renderPartialCtx` to record both `db_ms` and `render_ms`.
- `loadGamesOdds` verifies every requested game matches `weekID` before using `OddsForWeek`, falling back to `OddsForGames` when `weekID <= 0` or any game is cross-week.
- Production latency targets (p50 under 500 ms on uncontended slip, panel, share-card, and pick routes) still await verification in Cloud Run logs after deploy; local tests verified warm-cache reuse (with `DROP TABLE odds`), output parity, and non-zero `db_ms` / `render_ms` recording.

## Follow-ups

- Confirm uncontended `/slips/{id}`, `/panel`, `/share-card`, and `/pick` p50 latency drops below 500 ms and `db_ms` populates in Cloud Run logs on the next Sunday slate.
- Audit other hot routes still calling `renderPage`/`renderPartial` to switch any that drop `render_ms` from `PhaseTimings` to `renderPageCtx`/`renderPartialCtx`.
