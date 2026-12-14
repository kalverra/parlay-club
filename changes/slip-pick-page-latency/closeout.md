# Close-out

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
