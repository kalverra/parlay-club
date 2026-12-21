# Close-out

## Overview

### Before

```mermaid
flowchart TD
  MAIN["cmd/server"] -->|"4 deps + 6 narrow interfaces"| REF["internal/refresh"]
  REF -->|"runtime type assertions"| HTTP["*odds.Client (live HTTP)"]
  REF -->|"inline lines, props, enrich, credit floors"| DB["db.Store"]
  REPLAY["internal/replay"] -->|"drifted row mapping"| ARCHIVE["Archived odds JSON"]
  TESTS["Refresh and web tests"] -->|"~28 ad-hoc stubs"| REF
```

### After

```mermaid
flowchart TD
  MAIN["cmd/server"] -->|"PrimaryOdds + FallbackOdds"| REF["internal/refresh"]
  REF -->|"scheduling, backoff, rosters, SSE"| COORD["internal/oddsync.Coordinator"]
  COORD -->|"oddsync.Provider"| HTTP["*odds.Client (live HTTP)"]
  COORD -->|"pure mapping + merging"| DB["db.Store"]
  REPLAY["internal/replay"] -->|"shared MatchGames, MapLine, MapProps"| COORD
  TESTS["Refresh, web, and oddsync tests"] -->|"oddsync.MemoryProvider"| COORD
```

## Consequences

- **Easier:** Production wiring and tests use one `oddsync.Provider` port with a compile-time check for `*odds.Client` and one thread-safe `MemoryProvider` test adapter with lock-free hooks, replacing six narrow interfaces, runtime type assertions, and ~28 ad-hoc stubs.
- **Easier:** Credit floors, fallback gating, started-game immutability, lock-only enrichment, and chunked `UpsertOdds` writes live in one cohesive package tested directly without spinning up `refresh.Service`.
- **Easier:** Historical replay shares `MatchGames`, `MapLine`, and `MapProps` directly with live sync, eliminating the DraftKings `<ABBR> <Mascot>` team-total mapping drift without importing `internal/refresh`.
- **Harder:** Callers and test harnesses that previously left a single split interface nil or unimplemented now configure per-method error overrides (such as `odds.ErrNoAPIKey`) on `MemoryProvider` to distinguish unconfigured methods from empty responses.
- **Revisit:** Re-exporting `oddsync` source-key and credit-floor constants from `internal/refresh` keeps existing external references intact today, and can be trimmed if callers migrate directly to `internal/oddsync`.

## Alternatives considered

- **Keep odds orchestration inside `internal/refresh` and only share the replay mappers:** This would fix the DraftKings team-total drift, but it would leave six narrow provider interfaces, runtime type assertions, and test-stub sprawl inside an already crowded refresh package. It would also force `internal/replay` to import `internal/refresh` or keep duplicate helpers.
- **Split `LinesProvider`, `PropsProvider`, and enrichment into separate packages or interfaces:** Both live providers use `*odds.Client` and share the same HTTP contract. Splitting the port would recreate interface fragmentation, duplicate event matching, credit-floor checks, and merge rules, and force dual wiring in `cmd/server` and tests.

## Implementation notes

- `MapLine` guards against an empty `line.Team` before matching `game.HomeTeam` or `game.AwayTeam` so blank team strings cannot match unpopulated team fields.
- `MapProps` handles a nil player resolver by leaving `prop.PlayerName` unlinked instead of panicking.
- `PrefillGameProps` enforces the started-game immutability check alongside `SyncWeekLines` and `SyncGameProps`, and `replay.BuildMatchGames` delegates to `oddsync.MatchGames` as well as line and prop mapping.
- `MemoryProvider` invokes hook callbacks after releasing its mutex so concurrency and singleflight barrier tests cannot deadlock when hooks inspect or mutate provider state.
- `Coordinator` writes directly through `*db.Store` outside outer transactions, so callers must keep `store-sqlite-write-gate` in place to serialize concurrent SQLite writes.
- In tests that share a single `MemoryProvider` across `SyncWeekLines` and props calls, tests must seed `eventsCredits` explicitly; otherwise a zero balance from a free `Events` call overwrites a pre-seeded `sync_state` credit balance.

## Follow-ups

None.
