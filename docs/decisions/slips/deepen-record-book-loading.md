---
id: adr-deepen-record-book-loading
title: Deepen Record Book season loading and Process vs. Outcome
type: decision
summary: Deepen the record module with a store-backed service that wraps its existing pure aggregation functions and owns replay cache lookups, Pick-Em season assembly, member history, and slump-nudge preparation.
area: slips
touched:
    - internal/db
    - internal/record
    - internal/web
related:
    - record-book
    - routes
closed: "2026-12-21"
---

# Deepen Record Book season loading and Process vs. Outcome

## Context

The Record Book module only runs pure math on hand-assembled slices. Every caller has to fetch its own database rows,
wire the replay grade cache, and translate storage records into four mirror structs before it can build a season view.

Today, the web layer does all of that orchestration by hand. Loading a parlay season runs seven separate storage queries
plus a replay cache lookup, copies rows into four intermediate structs, and then re-scans the same slips and legs to
compute Process vs. Outcome labels and sole-killer leg badges on member profiles. Loading a Pick-Em season runs its own
query sequence and falls back to an N+1 per-user lookup whenever a former group member made picks earlier in the season.
Meanwhile, the open-slip screen repeats the same season-slip fetch, losing-streak scan, and replay cache lookup just to
build slump-nudge inputs and single-slip Process vs. Outcome badges.

Because the record module is shallow, business rules like sole-killer detection, season fallback order, and
losing-streak scanning are duplicated in HTTP handlers instead of living in one testable domain boundary.

## Goals and non-goals

**Why now:** Record Book surfaces have grown to cover parlay standings, grade transparency, member bet history, Pick-Em
standings, open-slip slump nudges, and graded-slip Process vs. Outcome badges. Adding any new record metric currently
means editing multi-query handler orchestration and duplicating translations.

**Goals:**

- Give the record module a store-backed service that owns season resolution, parlay season loading, replay cache wiring,
  and precomputed member bet history (including sole-killer attribution and Process vs. Outcome).
- Move Pick-Em season loading into the record service and replace the N+1 per-user lookup with a single batched user
  query.
- Serve slump-nudge inputs and single-slip Process vs. Outcome from the record service so the slip screen stops touching
  the replay cache or scanning losing streaks directly.
- Remove the four mirror-struct translators and duplicate sole-killer and streak logic from the web layer while keeping
  the pure aggregation core intact.

**Non-goals:**

- Changing Record Book math, leaderboard ranking, tag rules, Parlay grade replay logic, or Pick-Em scoring.
- Changing any HTTP route, query parameter, HTML template, or rendered copy.
- Adding new caching layers or database schema migrations.

## Decision

Deepen the record module with a store-backed service that wraps its existing pure aggregation functions and owns replay
cache lookups, Pick-Em season assembly, member history, and slump-nudge preparation. Web handlers call one method per
screen and map the returned domain report straight into view models.

### Before

```mermaid
flowchart LR
  WEB_REC["Web Record Book<br/>7 queries, 4 struct copies,<br/>sole-killer scan, N+1 Pick-Em users"] --> DB[("Storage")]
  WEB_REC --> REPLAY["Replay cache"]
  WEB_REC --> REC["Record module<br/>pure math only"]
  WEB_REC --> PICKEM["Pick-Em module<br/>pure math only"]
  WEB_SLIP["Web Slip screen<br/>streak scan + replay lookup"] --> DB
  WEB_SLIP --> REPLAY
```

### After

```mermaid
flowchart LR
  WEB_REC["Web Record Book<br/>thin view mapping"]
  REC_SVC["Record service<br/>season & Pick-Em loading,<br/>member history, slump & outcome"]
  WEB_REC --> REC_SVC
  WEB_SLIP["Web Slip screen<br/>thin view mapping"] --> REC_SVC
  REC_SVC --> DB[("Storage<br/>batched Pick-Em users")]
  REC_SVC --> REPLAY["Replay cache"]
  REC_SVC --> REC_PURE["Record pure core"]
  REC_SVC --> PICKEM["Pick-Em pure core"]
```

**Why this beats alternatives:** Keeping the record module pure and moving orchestration into a helper inside the web
package would still leave domain rules trapped in the HTTP layer and unavailable to tests or other callers. Pushing
storage queries directly into the pure aggregation functions would break fast, database-free unit tests. Layering a
store-backed service beside the pure core inside the record module gives callers a single deep interface while keeping
the math independently testable.

`complexity` is `medium` because the change coordinates seams across storage, the record domain, and multiple web
handlers while keeping the import graph acyclic and preserving season-fallback and replay-error behavior. `risk` is
`medium` because the refactor rewires four user-facing screens (parlay Record Book, Pick-Em Record Book, member history,
and slip slump/outcome badges) where subtle edge cases like former members or ungraded slips rely on cross-package
handler coverage.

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
