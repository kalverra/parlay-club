---
slug: odds-sync-coordinator
status: implementing
created: "2026-12-21"
depends_on:
    - store-sqlite-write-gate
    - unified-market-catalog
area: odds-and-refresh
complexity: medium
risk: medium
---

# Unify odds sync coordination and shared row mapping

## Context

Odds syncing is split across the background refresh service behind six narrow provider interfaces and runtime type
assertions. Even though both live odds providers speak the same HTTP shape, callers and tests have to wire up different
subsets of those interfaces depending on whether they fetch game lines, bulk props, fallback props, or market-scoped
enrichment. That split has produced roughly 28 test stubs across refresh and web tests, each re-implementing a slice of
the same provider contract.

Row mapping is also duplicated. The historical replay loader keeps its own copy of line-to-row and prop-to-row
conversion logic instead of sharing it with live sync. The two copies have already drifted: live sync resolves
DraftKings team-total labels that prefix the team abbreviation, while replay silently drops them.

## Goals and non-goals

**Why now:** The database write gate and unified market catalog are landing in parallel, removing the two reasons odds
syncing stayed coupled to the refresh service. Extracting odds coordination now puts all credit-sensitive odds logic in
one place and stops mapping drift before more markets are added.

**Goals:**

- Move primary fetching, fallback gating, credit-floor enforcement, sync-credit updates, and lock-time deep-link
  enrichment into one cohesive odds-sync coordinator.
- Collapse the six fragmented odds interfaces and all runtime type assertions into a single provider port backed by one
  production HTTP adapter and one shared in-memory test adapter.
- Share one pure line-to-row and prop-to-row mapping and merging layer between live sync and historical replay so both
  produce identical rows, including DraftKings team totals.
- Keep existing credit floors, fallback rules, Parlay-only pre-fill behavior, and lock-only enrichment semantics
  unchanged.

**Non-goals:**

- Changing credit-floor thresholds, staleness windows, or pre-fill schedules.
- Refactoring non-odds refresh sources such as scoreboard, weather, rosters, summaries, game logs, or nflverse.
- Altering how odds rows or sync records are stored in the database.

## Decision

Extract a dedicated odds-sync coordinator module with one unified provider port and shared pure row-mapping helpers,
used by both live refresh and historical replay.

### Before

```mermaid
flowchart TD
  REFRESH["Refresh service"] -->|"6 narrow interfaces + runtime type assertions"| HTTP["Live odds HTTP clients"]
  REFRESH -->|"inline lines, props, enrich, credit floors"| STORE["Database"]
  REFRESH -->|"live row mapping"| STORE
  REPLAY["Replay loader"] -->|"drifted copy of row mapping"| ARCHIVE["Archived odds JSON"]
  TESTS["Refresh and web tests"] -->|"~28 ad-hoc stubs"| REFRESH
```

### After

```mermaid
flowchart TD
  REFRESH["Refresh service (scheduling, backoff, SSE)"] --> COORD["Odds sync coordinator"]
  COORD -->|"1 unified provider port"| HTTP["Production HTTP adapter"]
  COORD -->|"pure mapping + merging"| STORE["Database"]
  REPLAY["Replay loader"] -->|"shared pure mapping"| COORD
  TESTS["Refresh and web tests"] -->|"1 shared in-memory adapter"| COORD
```

**Why this beats alternatives:** Leaving odds orchestration in the refresh service and only sharing the replay mappers
would fix the DraftKings team-total drift, but it would leave six narrow provider interfaces, runtime type assertions,
and test-stub sprawl inside an already crowded refresh package. Splitting lines, props, and enrichment into separate
packages would repeat the same interface fragmentation at the package boundary and duplicate event matching,
credit-floor checks, and row merging across three places.

**Complexity (`medium`):** The change spans multiple packages and seams—introducing a new coordinator and provider port
while preserving credit-floor, fallback, merge, and lock-enrichment invariants across live refresh, replay, and server
wiring.

**Risk (`medium`):** A mistake in credit-floor checks, fallback gating, or enrichment merge rules could spend scarce API
credits or drop sportsbook deep links, though deterministic unit and integration tests using the shared in-memory
adapter catch contract drift and mapping regressions without hitting live APIs.
