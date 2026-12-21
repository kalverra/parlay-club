# Close-out

## Overview

### Before

```mermaid
flowchart LR
  WEB_REC["Web Record Book<br/>7 queries, 4 struct copies,<br/>sole-killer scan, N+1 Pick-Em users"] --> DB[("Storage")]
  WEB_REC --> REPLAY["Replay cache"]
  WEB_REC --> REC["Record module<br/>pure math only"]
  WEB_REC --> PICKEM["Pick-Em module<br/>pure math only"]
  WEB_HOME["Web Home snapshot<br/>manual struct copy"] --> REC
  WEB_SLIP["Web Slip screen<br/>streak scan + replay lookup"] --> DB
  WEB_SLIP --> REPLAY
```

### After

```mermaid
flowchart LR
  WEB_REC["Web Record Book<br/>thin view mapping"] --> REC_SVC["Record service<br/>season & Pick-Em loading,<br/>member history, slump & outcome"]
  WEB_SLIP["Web Slip screen<br/>thin view mapping"] --> REC_SVC
  WEB_HOME["Web Home snapshot"] --> REC_BUILD["Record pure core<br/>Build, BuildTransparency,<br/>BuildFromGradedSlips"]
  REC_SVC --> DB[("Storage<br/>batched Pick-Em users")]
  REC_SVC --> REPLAY["Replay cache"]
  REC_SVC --> REC_BUILD
  REC_SVC --> PICKEM["Pick-Em pure core"]
```

## Consequences

- **Easier:** Adding a Record Book metric or reusing season, Pick-Em, slump-nudge, or Process vs. Outcome logic happens in one store-backed service with one sole-killer rule, without duplicating queries or struct copies in handlers.
- **Easier:** Pick-Em season loading resolves active members and departed pickers in one `UNION` query instead of per-user lookups.
- **Easier:** Pure aggregation (`Build`, `BuildTransparency`, `BuildFromGradedSlips`) stays database-free and fast to test.
- **Harder:** `internal/record` now imports `internal/db` and `internal/pickem`, so its package surface mixes pure math with store-backed orchestration.
- **Harder:** `web.Dependencies` carries both `ReplayCache` (for shared invalidation) and `Record` (for handler reads), so callers must keep them pointed at the same store and cache when wiring custom dependencies.
- **Revisit:** If `slips.Service` stops needing direct cache invalidation from `web`, drop `ReplayCache` from `web.Dependencies` so `Record` is the single dependency.

## Alternatives considered

- **Keep `internal/record` pure and move loading into a `web` helper:** Rejected because domain rules (season fallback, sole-killer attribution, losing-streak scanning) would stay trapped in the HTTP package.
- **Push storage queries into `record.Build` directly:** Rejected because it would break fast, database-free unit tests covering tags, tie-breakers, and transparency.
- **Replace `ReplayCache` with `Record` alone on `web.Dependencies`:** Rejected because `cmd/server/main.go` and sandbox wiring share one `*replay.Cache` between `slips.Service` (for invalidation) and `web`. Defaulting `deps.Record` inside `NewWithDeps` and `NewShareHandler` hides `ReplayCache.GetOrCompute` from handlers without caller churn.

## Implementation notes

- `soleKillerLegID` wraps a `soleKillerLeg(parlay.Result, []Leg) (Leg, bool)` helper because existing unit tests construct legs with zero `ID`.
- `db.Store.LatestWeek` signals an empty table with `db.ErrWeekNotFound` rather than a boolean return value, so season fallback checks `errors.Is(err, db.ErrWeekNotFound)`.
- `home.go` relied on the deleted graded-slip translator, so the group record snapshot now calls `record.BuildFromGradedSlips` (sharing `toRecordSlips` with `Service.LoadSeason`).
- `slipHandlers.recordService()` lazily constructs a `*record.Service` from `deps.Store` and `deps.ReplayCache` when `deps.Record` is nil, so unit tests that instantiate `slipHandlers` directly still work.
- If `ReplayCache` is nil or `GetOrCompute` fails, `record.Service` logs a warning and returns empty replay grades so pages degrade to ungraded output instead of failing.

## Follow-ups

None.
