# Design: Unify odds sync coordination and shared row mapping

## Key decisions

- **Approach:** Extract a deep `internal/oddsync` package that owns the unified `Provider` port, a shared
  `MemoryProvider` test adapter, primary/fallback/lock-enrichment orchestration, credit-floor enforcement, `sync_state`
  credit/enrichment writes, and pure line/prop-to-`db.Odds` mapping and merging. Have `internal/refresh` delegate odds
  operations to `*oddsync.Coordinator`, and have `internal/replay` call `oddsync.MapLine` and `oddsync.MapProps`
  directly. Rule out keeping odds orchestration inside `internal/refresh` (which leaves `refresh.Service` overloaded and
  forces `internal/replay` to either import `internal/refresh` or keep duplicated mappers).
- **Touches:** Adds `internal/oddsync`. Updates `internal/refresh` (`Deps`, `New`, `sources.go`, `research.go`,
  `refresh.go`, and refresh tests), `internal/replay/replay.go`, `cmd/server/main.go`, `cmd/server/sandbox.go`, and
  `internal/web/*_test.go`. Leaves `db.Store` schema, `internal/ingest/odds` HTTP parsing, staleness windows,
  credit-floor thresholds, and non-odds refresh sources unchanged.
- **Done when:** All six odds interfaces (`LinesClient`, `PropsClient`, `FallbackPropsClient`, `marketLinesClient`,
  `marketPropsClient`, and the inline `enrichEventsClient` interface) and runtime type assertions are removed;
  `internal/replay` has no local `mapLineToDBOdds` or `mapPropsToArchivedOdds` copies and maps DraftKings team totals
  identically to live sync; and refresh/web odds tests use `oddsync.MemoryProvider` instead of ad-hoc stubs.

## Context

Today, odds coordination is spread across three files in `internal/refresh` (`refresh.go`, `sources.go`, `research.go`)
and duplicated in `internal/replay/replay.go`:

- `internal/refresh/refresh.go` defines five odds interfaces (`LinesClient`, `PropsClient`, `FallbackPropsClient`,
  `marketLinesClient`, `marketPropsClient`), an inline anonymous `Events` interface in `enrichEventsClient`, and four
  `Deps` fields (`Lines`, `FallbackLines`, `Props`, `FallbackProps`). `refresh.New` downcasts `Deps.Lines` to
  `PropsClient` and `Deps.FallbackLines` to `FallbackPropsClient`. `enrichWeekLinesForMarkets` and
  `enrichGamePropsForMarkets` runtime type-assert `marketLinesClient` and `marketPropsClient`.
- In production (`cmd/server/main.go`), both `Lines` and `FallbackLines` are `*odds.Client`, which already implements
  all six methods (`Events`, `Lines`, `LinesForMarkets`, `Props`, `EventProps`, `EventPropsForMarkets`).
- `internal/replay/replay.go` maintains separate copies (`mapLineToDBOdds` and `mapPropsToArchivedOdds`) that diverged
  from `internal/refresh`: `mapPropsToArchivedOdds` only matches `game.HomeName`/`game.HomeTeam` and
  `game.AwayName`/`game.AwayTeam` for `MarketTeamTotal`, dropping DraftKings' `<ABBR> <Mascot>` labels (e.g.,
  `"PHI Eagles"`) that `matchTeamTotalSubject` handles in `internal/refresh/research.go`.

Two prerequisite changes simplify this extraction:

- `store-sqlite-write-gate` moves SQLite write serialization into `*db.Store`, so `internal/oddsync` can write directly
  through `*db.Store` without holding `refresh.Service.withWriteLock`.
- `unified-market-catalog` centralizes market keys and line/prop classification so mapping and enrichment read one
  catalog.

### Before

```mermaid
flowchart TD
  MAIN["cmd/server/main.go"] -->|"Lines + FallbackLines (*odds.Client)"| REF["internal/refresh"]
  REF -->|"type assert PropsClient / FallbackPropsClient"| REF
  REF -->|"type assert marketLinesClient / marketPropsClient"| ODDS["internal/ingest/odds (*odds.Client)"]
  REF -->|"oddsRow + mapPropsToOdds + mergeOdds"| DB["internal/db (*db.Store)"]
  REPLAY["internal/replay/replay.go"] -->|"drifted mapLineToDBOdds + mapPropsToArchivedOdds"| DB
  TESTS["refresh + web tests"] -->|"~28 ad-hoc stubs"| REF
```

Invariants that must hold:

- **Credit floors:** `LinesFloor = 50`, `PropsFloor = 150`, `EnrichFloor = 40`, `FallbackFloor = 25`. The free `Events`
  call always runs first and persists the refreshed balance in `sync_state` before checking the floor.
- **Fallback gating:** The Odds API fallback runs for lines/props only when Parlay API is nil, returns
  `odds.ErrNoAPIKey`, fails, sits below floor, or returns zero rows. Pre-fill props are strictly Parlay-only and never
  call fallback.
- **Lock-only enrichment:** Scoped to `draftkings` and `fanduel` and only missing/stale market keys on upcoming legs of
  locked slips. Preserves preferred `42.*` FanDuel links on unchanged lines, never overwrites `IsAlt` rows, and records
  per-market enrichment keys without bumping `OddsPropsSource`.
- **Started-game immutability:** Lines and props for games at or past kickoff are never overwritten.
- **`OddsEventID` preservation:** Fallback event IDs only backfill games whose `OddsEventID` is nil so transient Parlay
  API outages do not overwrite Parlay event IDs.

## Approach

### Package layout and dependency graph

`internal/oddsync` sits between `internal/ingest/odds` + `internal/db` and its two consumers (`internal/refresh` and
`internal/replay`). `internal/replay` never imports `internal/refresh`.

### After

```mermaid
flowchart TD
  MAIN["cmd/server/main.go"] -->|"PrimaryOdds + FallbackOdds (*odds.Client)"| REF["internal/refresh.Service"]
  REF -->|"scheduling, singleflight, backoff, rosters, SSE"| COORD["internal/oddsync.Coordinator"]
  COORD -->|"oddsync.Provider"| CLIENT["*odds.Client (prod HTTP adapter)"]
  COORD -->|"MapLines, MapProps, MergeOdds, MergeEnrichedOdds"| DB["*db.Store"]
  REPLAY["internal/replay/replay.go"] -->|"MapLine, MapProps"| MAP["internal/oddsync (pure mapping)"]
  TESTS["refresh + web + oddsync tests"] -->|"oddsync.Provider"| MEM["*oddsync.MemoryProvider"]
```

### Unified Provider port and two adapters

`internal/oddsync/provider.go` defines one port covering every odds operation:

```go
package oddsync

type Provider interface {
	Events(ctx context.Context) ([]odds.Event, odds.Credits, error)
	Lines(ctx context.Context) ([]odds.Line, odds.Credits, error)
	LinesForMarkets(ctx context.Context, markets, bookmakers []string) ([]odds.Line, odds.Credits, error)
	Props(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	EventProps(ctx context.Context, eventID string) ([]odds.Prop, odds.Credits, error)
	EventPropsForMarkets(ctx context.Context, eventID string, markets, bookmakers []string) ([]odds.Prop, odds.Credits, error)
}
```

Two adapters implement `Provider`:

1. **Production HTTP adapter:** `*odds.Client` in `internal/ingest/odds` already implements all six methods with
   identical signatures. A compile-time assertion `var _ Provider = (*odds.Client)(nil)` guarantees drift fails the
   build with zero wrapper overhead.
2. **In-memory test adapter:** `MemoryProvider` in `internal/oddsync/memory.go` (exported so `internal/refresh`,
   `internal/web`, and `cmd/server` tests share it). Holds thread-safe fixtures (`EventsData`, `LinesData`,
   `PropsByEvent`, `EventPropsByEvent`, `Credits`, per-method errors), optional hook callbacks (`OnEvents`, `OnLines`,
   `OnLinesForMarkets`, `OnProps`, `OnEventProps`, `OnEventPropsForMarkets`) for concurrency/barrier tests, and call
   logs (`Calls`, `ScopedLineReqs`, `ScopedPropReqs`).

### Pure mapping and merging

`internal/oddsync/map.go` and `internal/oddsync/merge.go` hold pure functions with zero database or network side
effects:

- `MatchGames(games []db.Game) []odds.MatchGame`
- `MapLine(game db.Game, line odds.Line, fetchedAt time.Time) (db.Odds, error)` — maps `MarketML`, `MarketSpread`
  (matching `game.HomeName`/`game.HomeTeam` and `game.AwayName`/`game.AwayTeam`), and `MarketTotal`; preserves `Link`,
  `Sid`, `EventSid`, and `FetchedAt`.
- `MapLines(lines []odds.Line, matches map[string]string, byID map[string]db.Game, now time.Time) ([]db.Odds, error)` —
  drops lines for other weeks and games that are not `GameScheduled` or have kicked off, then delegates to `MapLine`.
- `MatchTeamTotalSubject(subject string, game db.Game) (string, bool)` — resolves exact abbreviation, exact full name,
  or `<ABBR> <Mascot>` (DraftKings format such as `"PHI Eagles"`).
- `MapProps(game, props, resolver, fetchedAt, onUnmatchedTeam) []db.Odds` (`game db.Game`, `props []odds.Prop`,
  `resolver *db.BatchPlayerResolver`, `fetchedAt time.Time`, `onUnmatchedTeam func(subject string)`) — maps team totals
  via `MatchTeamTotalSubject`, resolves player props via `resolver`, and deduplicates colliding
  `(gameID, book, marketType, team, playerName, side, lineKey)` rows using `db.OddsCandidate` and
  `db.PreferOddsCandidate`.
- `MergeOdds(primary, secondary []db.Odds) []db.Odds` and `MergeEnrichedOdds(existing, incoming []db.Odds) []db.Odds` —
  preserve `42.*` FanDuel link priority, backfill `EventSid` per `(gameID, book)`, isolate `IsAlt` rungs by exact
  `lineKey`, and drop stale `IsAlt` rows colliding with moved primary lines (`dropAltRowsMatchingPrimary`).

`internal/replay/replay.go` deletes `mapLineToDBOdds` and `mapPropsToArchivedOdds` and calls `oddsync.MapLine` and
`oddsync.MapProps` directly.

### Coordinator API and orchestration flow

`internal/oddsync/coordinator.go` and `internal/oddsync/enrich.go` own all odds sync state transitions and `sync_state`
writes:

- Exported constants (re-exported by `internal/refresh` where external callers reference them): `LinesFloor` (50),
  `PropsFloor` (150), `EnrichFloor` (40), `FallbackFloor` (25), `EnrichBookmakers`
  (`[]string{"draftkings", "fanduel"}`), and source keys (`OddsLinesSource`, `TheOddsAPISource`,
  `OddsLinesEnrichSource`, `OddsPropsSource`, `OddsPropsEnrichSource`, `OddsLinesMarketEnrichSource`,
  `OddsPropsMarketEnrichSource`).
- `Coordinator` struct holds `store *db.Store`, `primary Provider`, `fallback Provider`, and `logger zerolog.Logger`,
  constructed via `oddsync.New(oddsync.Config{...})`.
- Methods:
  - `HasLinesProvider() bool`, `HasPropsProvider() bool`, `HasFallback() bool` — lets `refresh.Service` skip no-op kicks
    without inspecting provider fields.
  - `SyncWeekLines(ctx context.Context, games []db.Game, now time.Time) (bool, error)` — primary `Events` +
    `SetSyncCredits` + `LinesFloor` check + `Lines`; invokes `fallback` (with `archive.WithKey(ctx, TheOddsAPISource)`)
    only when primary is disabled, errored, below floor, or returned zero rows; merges rows via `MergeOdds`; writes
    event matches, `UpsertOdds`, and `sync_state` (`OddsLinesSource`, plus `OddsLinesEnrichSource` when fallback bought
    lines).
  - `SyncGameProps(ctx context.Context, game db.Game, now time.Time) (bool, error)` — primary Parlay props (reusing
    cached `game.OddsEventID` and `OddsLinesSource` balance when present, otherwise calling `Events`); fallback
    `EventProps` when primary unbought or empty; loads rosters/matches/aliases, calls `MapProps`, persists
    `resolver.NewMatches()`, writes `UpsertOdds` and `sync_state`.
  - `PrefillGameProps(ctx context.Context, game db.Game, now time.Time) (bought bool, changed bool, err error)` —
    Parlay-only bulk props for morning pre-fill; never touches `fallback`.
  - `FetchEnrichMatches(ctx context.Context, games []db.Game, now time.Time) (map[string]string, bool, error)` — calls
    `fallback.Events`, records `TheOddsAPISource` credits, enforces `EnrichFloor`, returns matched event IDs.
  - `EnrichWeekLines(ctx, weekID, games, matches, markets, now) (bool, error)` (`weekID int64`, `games []db.Game`,
    `matches map[string]string`, `markets []string`, `now time.Time`) — calls
    `fallback.LinesForMarkets(fallbackCtx, markets, EnrichBookmakers)`, records credits, merges into existing non-prop
    rows via `MergeEnrichedOdds`, writes `UpsertOdds` and per-market `OddsLinesMarketEnrichSource`.
  - `EnrichGameProps(ctx context.Context, game db.Game, eventID string, markets []string, now time.Time) (bool, error)`
    — calls `fallback.EventPropsForMarkets(fallbackCtx, eventID, markets, EnrichBookmakers)`, records credits, maps and
    merges into existing prop rows via `MergeEnrichedOdds`, writes `UpsertOdds` and per-market
    `OddsPropsMarketEnrichSource` without bumping `OddsPropsSource`.

```mermaid
sequenceDiagram
  participant Ref as refresh.Service
  participant Coord as oddsync.Coordinator
  participant Prim as Primary (Parlay API)
  participant Fall as Fallback (The Odds API)
  participant DB as db.Store

  Ref->>Coord: SyncWeekLines(ctx, games, now)
  Coord->>Prim: Events(ctx)
  Prim-->>Coord: events, credits
  Coord->>DB: SetSyncCredits(OddsLinesSource, credits.Remaining)
  alt credits.Remaining >= LinesFloor
    Coord->>Prim: Lines(ctx)
    Prim-->>Coord: lines, lineCredits
    Coord->>DB: SetSyncCredits(OddsLinesSource, lineCredits.Remaining)
  end
  alt primary disabled, failed, below floor, or 0 rows
    Coord->>Fall: Events(archiveCtx)
    Fall-->>Coord: events, credits
    Coord->>DB: RecordSync(TheOddsAPISource, now, credits.Remaining)
    opt credits.Remaining >= FallbackFloor
      Coord->>Fall: Lines(archiveCtx)
      Fall-->>Coord: lines, lineCredits
      Coord->>DB: RecordSync(TheOddsAPISource, now, lineCredits.Remaining)
    end
  end
  Coord->>DB: SetGameOddsEvent + UpsertOdds + RecordSync
  Coord-->>Ref: changed, err
  opt changed
    Ref->>Ref: syncUnplacedLegLines + publishWeek
  end
```

### Slimmed `internal/refresh` seam

- `refresh.Deps` replaces `Lines`, `FallbackLines`, `Props`, and `FallbackProps` with `PrimaryOdds oddsync.Provider` and
  `FallbackOdds oddsync.Provider`.
- `refresh.New` constructs `s.odds = oddsync.New(...)` once; all six interfaces and runtime type assertions disappear.
- `refresh.Service` keeps scheduling, staleness windows, singleflight, failure backoff, pre-prop roster sync,
  `syncUnplacedLegLines`, and `publishWeek`. When `s.odds` reports `changed == true`, `refresh.Service` runs
  `syncUnplacedLegLines` and `publishWeek`.
- `cmd/server/main.go` and `cmd/server/sandbox.go` pass `PrimaryOdds` and `FallbackOdds` (`*odds.Client`).

### Rejected alternatives

- **Keeping a `Coordinator` sub-struct inside `internal/refresh`:** Avoids a new package, but `internal/replay` would
  either have to import `internal/refresh` (pulling in background goroutines, ESPN/weather/nflverse clients, and SSE) or
  keep its drifted mapping copy.
- **Splitting `LinesProvider` and `PropsProvider` interfaces:** Both production providers use `*odds.Client`. Splitting
  the port reintroduces downcasts or dual wiring in `cmd/server` and tests without any real consumer that needs only
  half the port.

## Verification

- **Pure mapping parity (`internal/oddsync` and `internal/replay`):** Table-driven tests verify `MapLine` (ML/spread by
  full name and abbreviation, total, invalid team/market errors) and `MapProps` (DraftKings `"PHI Eagles"` team totals,
  player alias resolution, candidate richness tie-breaking). A replay integration test feeds archived DraftKings
  team-total JSON through `loadArchivedGameOddsAt` and asserts the mapped rows match live sync.
- **Merge invariants (`internal/oddsync`):** Tests verify `MergeOdds` (unlinked primary adopts secondary
  link/line/price, linked primary retains its line, `42.*` FanDuel link beats non-42, `EventSid` backfills per
  game/book, colliding `IsAlt` rows are dropped) and `MergeEnrichedOdds` (fresher enriched row updates link/line/price
  unless downgrading a `42.*` FanDuel link on an unchanged line).
- **Orchestration and credit floors (`internal/oddsync` and `internal/refresh`):** `MemoryProvider` tests exercise all
  four credit floors (`LinesFloor`, `PropsFloor`, `FallbackFloor`, `EnrichFloor`), `odds.ErrNoAPIKey` handling, fallback
  gating on primary error/below-floor/zero rows, Parlay-only `PrefillGameProps`, `OddsEventID` preservation across
  primary outages, started-game immutability, and lock-only market-scoped enrichment recording per-market keys without
  bumping `OddsPropsSource`.
- **Standard suite:** `go test -race ./... && golangci-lint run`.

## Risks

- **Archive and `sync_state` key drift:** Changing a source key or omitting `archive.WithKey(ctx, TheOddsAPISource)`
  would break replay archive lookup or staleness checks. Mitigated by keeping canonical key strings in
  `internal/oddsync` (re-exported in `internal/refresh`) and asserting exact `sync_state` and archive keys in tests.
- **Error-sentinel and backoff regressions:** `refresh.Service` treats `odds.ErrNoAPIKey` differently from transient
  provider errors (no 5-minute backoff, no pre-fill error). Mitigated by preserving exact `odds.ErrNoAPIKey` returns and
  `errors.Join` behavior in `Coordinator`.
- **SQLite write serialization dependency:** `Coordinator` writes directly through `*db.Store`, relying on
  `store-sqlite-write-gate` to serialize concurrent writes. Enforced by
  `depends_on: [store-sqlite-write-gate, unified-market-catalog]`.
- **Weakened concurrency tests during fake consolidation:** Replacing ad-hoc blocking fakes with `MemoryProvider` could
  drop synchronization points if hooks are omitted. Mitigated by providing per-method callback hooks on `MemoryProvider`
  and preserving every barrier/singleflight assertion in `internal/refresh` and `internal/web` tests.

## TODO

### Phase 1: Extract `internal/oddsync` port, test adapter, and pure mapping

Complexity: low (additive leaf package extracting existing pure mapping, deduplication, and merge helpers with clear
contracts)

Risk: low (no live callers switched yet; fully covered by deterministic unit tests)

- [x] Create `internal/oddsync` with the unified `Provider` interface (plus compile-time `*odds.Client` check), exported
      credit-floor and source-key constants, and the shared `MemoryProvider` test adapter with call recording and hook
      callbacks, verified by unit tests.
- [x] Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`, `MergeOdds`, and
      `MergeEnrichedOdds` in `internal/oddsync` with unit tests covering ML/spread/total mapping, DraftKings team-total
      subjects, player-candidate deduplication, FanDuel `42.*` link priority, and `IsAlt` collision dropping.

### Phase 2: Move odds coordination into `oddsync.Coordinator` and wire `refresh` and `server`

Complexity: medium (multi-seam refactor moving lines, props, pre-fill, and lock-enrichment orchestration out of
`internal/refresh` while preserving singleflight, backoff, `ErrNoAPIKey` handling, and post-write notifications)

Risk: medium (touches live odds sync, credit-floor guards, and lock-time enrichment; verified by deterministic
`MemoryProvider` integration tests)

- [x] Implement `oddsync.Coordinator` (`SyncWeekLines`, `SyncGameProps`, `PrefillGameProps`, `FetchEnrichMatches`,
      `EnrichWeekLines`, `EnrichGameProps`) with unit tests verifying all four credit floors, fallback triggers,
      Parlay-only pre-fill, `OddsEventID` preservation, and `sync_state`/archive key writes.
- [x] Replace the six odds interfaces and runtime type assertions in `internal/refresh` (`Deps`, `New`, `sources.go`,
      `research.go`, `refresh.go`) with `PrimaryOdds`/`FallbackOdds` (`oddsync.Provider`) delegating to
      `*oddsync.Coordinator`, and update `cmd/server/main.go` and `cmd/server/sandbox.go`.
- [x] Migrate `internal/refresh/*_test.go` and `internal/web/*_test.go` odds stubs to `oddsync.MemoryProvider`, keeping
      all concurrency, pre-fill, pick-refresh, and export-enrichment assertions passing.

### Phase 3: Share pure row mapping with `internal/replay`

Complexity: low (replacing two local helper functions in `internal/replay/replay.go` with calls to `oddsync.MapLine` and
`oddsync.MapProps`)

Risk: low (pure mapping swap with direct replay regression tests and no external side effects)

- [x] Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapLine` and
      `oddsync.MapProps`, and add a replay test confirming DraftKings team-total subjects (such as `"PHI Eagles"`) map
      identically to live sync.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
