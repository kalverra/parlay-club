# Design: Unify Pick Board loading, caching, and suggestions

## Key decisions

- **Approach:** Introduce a deep `board.Loader` in `internal/board` backed by `*db.Store` that owns the
  `Store.OddsVersion()`-keyed week board cache (supporting both primary-only and with-alts base rows), scoped
  single-game board assembly (`GameByID`, `OddsForGame`, two-team `RosterForTeams`), cross-game slip-leg signal loading,
  and a unified `board.Suggestions` entry point dispatching between `SelectHighlights` and `OptimizeParlays`. Wire one
  `*board.Loader` onto `web.Dependencies` and migrate all web board pipelines to it.
- **Touches:** `internal/board` (new `loader.go`, `suggestions.go`, and tests), `internal/web/routes.go`,
  `internal/web/pick.go`, `internal/web/slips.go`, `internal/web/research.go`, `internal/web/games.go`,
  `internal/web/player.go`, `internal/web/suggest.go`, and `internal/web/slips_unit_test.go`. Must not change:
  `db.CurrentOdds` filtering, `board.BuildDualBook` / `BuildDualBookWithAlts` pairing rules, route URLs, HTMX swap
  targets, or highlight/optimizer ranking behavior.
- **Done when:** All five duplicate 5-step board pipelines (plus search autofill) call `board.Loader`, opening a slip or
  research explore after a pick-board load hits the shared `OddsVersion` cache with zero extra `OddsForWeek` queries,
  single-game endpoints (`pickDetailData`, `pickPairRow`, `props`, `loadBetResearch`) still execute only scoped
  single-game reads, and `go test -race ./...` passes.

## Context

Today, `internal/board` exposes pure builders (`BuildDualBook`, `BuildDualBookWithAlts`, `OverlayMine`, `ScoreRows`,
`BuildSlate`, `LineGroupForLeg`, `SelectHighlights`, `OptimizeParlays`), while `internal/web` orchestrates storage
reads, caching, and signal loading across six files:

- `internal/web/pick.go` defines `pickBoardCache` on `slipHandlers`, keyed by `(weekID, homeBook)` and invalidated by
  `Store.OddsVersion()`. `pickPageData`, `pickSlateData`, `pickResults`, and `pickDockData` use `pickBoardRows`.
  `pickDetailData` and `pickPairRow` bypass the week cache and run scoped `GameByID`, `OddsForGame`, and two-team
  `RosterForTeams` queries; `pickDetailData` also loads `GamesForWeek` and merges all slip leg player IDs into
  `analyzer.LoadBoardSignals` so fit ranking sees legs in other games.
- `internal/web/slips.go` runs uncached `OddsForWeek` + `RosterForTeams` + `BuildDualBook` in `slipBoardRows` and
  `slipSplitLinesForLegs`, and manually branches between `board.OptimizeParlays` (`targetLegs > 0`) and
  `board.SelectHighlights` in `slipHighlights`.
- `internal/web/research.go` runs uncached `OddsForWeek` + `RosterForTeams` + `BuildDualBook` +
  `analyzer.LoadBoardSignals` in `buildExplore`, and scoped single-game reads in `loadBetResearch`.
- `internal/web/games.go` (`props`) runs scoped `OddsForGame` + two-team `RosterForTeams` + `BuildDualBook` with zero
  `now` so started games still render cached props.
- `internal/web/player.go` (`loadStandaloneBody`, `loadSlipPlayer`) runs uncached `OddsForWeek` + `RosterForTeams` +
  `BuildDualBookWithAlts` + `loadBoardSignalsForRows` + `ScoreRows`.
- `internal/web/suggest.go` (`pickSuggest`, `researchSuggest`) runs uncached `OddsForWeek` + `RosterForTeams` +
  `BuildDualBook` on every autofill request.

### Before

```mermaid
flowchart TD
  subgraph Web["internal/web"]
    Pick["pick.go: pickBoardRows (pickBoardCache)\npickDetailData / pickPairRow (scoped)"]
    Slips["slips.go: slipBoardRows, slipSplitLinesForLegs\nslipHighlights (if targetLegs > 0)"]
    Research["research.go: buildExplore (uncached)\nloadBetResearch (scoped)"]
    Games["games.go: props (scoped, now=0)"]
    Player["player.go: loadStandaloneBody, loadSlipPlayer\n(uncached with alts)"]
    Suggest["suggest.go: pickSuggest, researchSuggest\n(uncached)"]
  end

  Store[("db.Store")]
  Board["internal/board pure builders"]
  Analyzer["analyzer.LoadBoardSignals"]

  Pick --> Store
  Pick --> Board
  Pick --> Analyzer
  Slips --> Store
  Slips --> Board
  Slips --> Analyzer
  Research --> Store
  Research --> Board
  Research --> Analyzer
  Games --> Store
  Games --> Board
  Player --> Store
  Player --> Board
  Player --> Analyzer
  Suggest --> Store
  Suggest --> Board
```

This change depends on `unified-market-catalog` so `board.Loader` builds directly against the unified market metadata
without carrying legacy market-table glue.

## Approach

### `board.Loader` seam and cache lifecycle

Add `internal/board/loader.go` owning a `*db.Store` reference and an `RWMutex`-guarded `weekBoardCache`:

```go
type Loader struct {
	store *db.Store
	cache weekBoardCache
}

func NewLoader(store *db.Store) *Loader
func (l *Loader) CacheStats() (hits, misses uint64)
```

The cache stores viewer-independent base rows keyed by:

```go
type weekCacheKey struct {
	weekID      int64
	homeBook    string
	includeAlts bool
}

type weekCacheEntry struct {
	version uint64
	rows    []Row
}
```

- **Cache invalidation:** Before reading from `cache`, `LoadWeek` reads `version := l.store.OddsVersion()`. A cached
  entry is valid only when `entry.version == version`. On a miss, `LoadWeek` fetches `OddsForWeek` and full-week
  `RosterForTeams` (reusing `req.Roster` when `len(req.Games) == len(allGames)` and `req.Roster != nil`), builds base
  rows with `mine = nil` and `now = time.Time{}` via `BuildDualBook` (or `BuildDualBookWithAlts` when `req.IncludeAlts`
  is true), and writes to the cache only if `l.store.OddsVersion() == version` so a concurrent odds upsert cannot be
  overwritten by stale rows.
- **Viewer isolation:** `LoadWeek` never returns or mutates the cached backing slice. It filters `baseRows` into a fresh
  `[]Row` slice by `req.Games` and `req.Now`, then calls `OverlayMine(rows, req.Mine)` and optional
  `ScoreRows(rows, boardGames)`. Because `OverlayMine` only writes value fields and fresh `*float64` copies, concurrent
  viewers safely share the same cached base slice.
- **Alts separation:** Keying by `includeAlts` lets `player.go` (`IncludeAlts: true`) share the `OddsVersion`-keyed week
  cache without inflating primary-only week reads (`pick.go`, `slips.go`, `research.go`, `suggest.go`) with alternate
  rungs.

### Week and scoped single-game methods

```go
type WeekRequest struct {
	WeekID      int64
	AllGames    []db.Game         // optional; loaded via GamesForWeek when nil
	Games       []db.Game         // scoped subset to return; defaults to AllGames
	Roster      []db.RosterPlayer // optional; reused when covering AllGames
	HomeBook    string
	Mine        []db.Leg
	Now         time.Time         // zero keeps started games
	IncludeAlts bool
	WithSignals bool
}

type WeekBoard struct {
	Rows  []Row
	Games map[string]analyzer.Game
	Stats map[string]analyzer.PlayerStats
}

func (l *Loader) LoadWeek(ctx context.Context, req WeekRequest) (WeekBoard, error)
```

To preserve the scoped single-game query performance that `docs/decisions/board-and-research/deepen-pick-board.md`
protected, `Loader` provides a separate `LoadGame` path that never touches `OddsForWeek` or full-week rosters:

```go
type GameRequest struct {
	GameID      string
	Game        *db.Game          // optional; skips GameByID when already loaded
	HomeBook    string
	Mine        []db.Leg
	Now         time.Time         // zero keeps started game (e.g., game props)
	IncludeAlts bool
	WithSignals bool
	// Cross-game slip-leg signal invariant: when a slip has legs in other games,
	// SignalGames provides the slip's eligible games and SlipLegs supplies their
	// player IDs so LoadBoardSignals covers every slip game and leg player.
	SignalGames []db.Game
	SlipLegs    []db.Leg
}

type GameBoard struct {
	Game   db.Game
	Odds   []db.Odds
	Roster []db.RosterPlayer
	Rows   []Row
	Games  map[string]analyzer.Game
	Stats  map[string]analyzer.PlayerStats
}

func (l *Loader) LoadGame(ctx context.Context, req GameRequest) (GameBoard, error)
```

`LoadGame` runs strictly scoped reads:

1. `Store.GameByID(ctx, req.GameID)` (skipped when `req.Game != nil`).
2. `Store.OddsForGame(ctx, game.ID)`.
3. `Store.RosterForTeams(ctx, []string{game.AwayTeam, game.HomeTeam})`.
4. `BuildDualBook` or `BuildDualBookWithAlts` over `[]db.Game{game}` with `req.Mine` and `req.Now`.
5. When `req.WithSignals && len(rows) > 0`: collects player IDs from `rows` plus any non-nil `leg.PlayerID` in
   `req.SlipLegs`, uses `req.SignalGames` when non-empty (falling back to `[]db.Game{game}`), calls
   `analyzer.LoadBoardSignals`, and runs `ScoreRows(rows, boardGames)`.

### After

```mermaid
sequenceDiagram
  participant Web as Web Handler
  participant Loader as board.Loader
  participant Cache as weekBoardCache
  participant Store as db.Store
  participant Analyzer as analyzer.LoadBoardSignals

  Note over Web,Store: Week-wide path (pick, slips, research explore, player, suggest)
  Web->>Loader: LoadWeek(WeekRequest)
  Loader->>Store: OddsVersion()
  Loader->>Cache: get(weekID, homeBook, includeAlts, version)
  alt cache miss
    Loader->>Store: OddsForWeek + full-week RosterForTeams
    Loader->>Loader: BuildDualBook / BuildDualBookWithAlts (viewer-independent)
    Loader->>Store: recheck OddsVersion()
    Loader->>Cache: set(key, version, baseRows)
  end
  Loader->>Loader: filter(Games, Now) + OverlayMine(Mine)
  opt WithSignals
    Loader->>Analyzer: LoadBoardSignals(Games, row playerIDs)
    Loader->>Loader: ScoreRows
  end
  Loader-->>Web: WeekBoard

  Note over Web,Store: Single-game path (pickDetail, pickPairRow, game props, bet research)
  Web->>Loader: LoadGame(GameRequest)
  Loader->>Store: GameByID (if nil) + OddsForGame + 2-team RosterForTeams
  Loader->>Loader: BuildDualBook / BuildDualBookWithAlts(game, Mine, Now)
  opt WithSignals
    Loader->>Analyzer: LoadBoardSignals(SignalGames or game, row + SlipLegs playerIDs)
    Loader->>Loader: ScoreRows
  end
  Loader-->>Web: GameBoard
```

### Unified `board.Suggestions` entry point

Add `internal/board/suggestions.go` with a single pure dispatch function so web callers stop branching on
`targetLegs > 0`:

```go
type SuggestionOptions struct {
	TargetLegs    int // 0 => SelectHighlights; 2..6 => OptimizeParlays
	MaxLegs       int
	MaxParlays    int
	MaxPerPlayer  int
	MaxPerGame    int
	SameGameOnly  bool
	ExcludePicked bool
	RiskMode      RiskMode
	SlipLegs      []analyzer.Leg
}

func Suggestions(
	rows []Row,
	games map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
	opts SuggestionOptions,
) HighlightSet
```

When `opts.TargetLegs > 0`, `Suggestions` delegates to `OptimizeParlays` and returns `HighlightSet{Parlays: ...}`.
Otherwise it delegates to `SelectHighlights`. `SelectHighlights` and `OptimizeParlays` remain exported for existing
direct unit tests and benchmarks.

### Web layer wiring and migration

- Add `Board *board.Loader` to `web.Dependencies` in `internal/web/routes.go`. In `NewWithDeps`, initialize
  `if deps.Board == nil && deps.Store != nil { deps.Board = board.NewLoader(deps.Store) }`, matching `ReplayCache` and
  `EvalCache`.
- Remove `boardCache pickBoardCache` from `slipHandlers` (`internal/web/slips.go`) and delete `pickBoardCache`,
  `pickBoardCacheKey`, `pickBoardCacheEntry`, `pickBoardRows`, and `filterBoardRows` from `internal/web/pick.go`.
- Migrate callers:
  - `web/pick.go`: `pickPageData`, `pickSlateData`, `pickResults`, `pickDockData` -> `LoadWeek`; `pickDetailData` and
    `pickPairRow` -> `LoadGame`; `gameHighlightsView` -> `board.Suggestions`.
  - `web/slips.go`: `slipBoardRows` and `slipSplitLinesForLegs` -> `LoadWeek`; `slipHighlights` -> `board.Suggestions`.
  - `web/research.go`: `buildExplore` -> `LoadWeek` (`WithSignals: true`); `loadBetResearch` -> `LoadGame`.
  - `web/games.go`: `props` -> `LoadGame` (`Now: time.Time{}`, `Game: &game`).
  - `web/player.go`: `loadStandaloneBody` and `loadSlipPlayer` -> `LoadWeek` (`IncludeAlts: true`, `WithSignals: true`).
  - `web/suggest.go`: `pickSuggest` and `researchSuggest` -> `LoadWeek`.
- Keep server phase timing (`AddBoardTiming`) around loader calls in `pick.go`, `slips.go`, and `games.go`.

### Trade-offs and rejected options

- **Single `Load` method that always warms the week cache:** Rejected because single-game HTMX endpoints
  (`pickDetailData`, `pickPairRow`, `props`) should not trigger a full-week odds and roster read on a cold cache;
  splitting `LoadWeek` and `LoadGame` keeps single-game latency bounded.
- **Caching raw `[]db.Odds` instead of built `[]board.Row`:** Rejected because `BuildDualBook` roster matching and
  two-book pairing dominate per-request CPU; caching viewer-independent `[]board.Row` avoids rebuilding on every hit.
- **Replacing `deepen-pick-board` ADR:** Not replacing it because `db.CurrentOdds` filtering, `BuildDualBook`,
  `BuildSlate`, and `LineGroupForLeg` stay unchanged; only its rejected alternative against storage-backed loading in
  `internal/board` is revisited with the scoped `LoadGame` split.

## Verification

- Standard suite: `go test -race ./...` and `golangci-lint run ./...` (plus `good-vibes check unified-board-loader`).
- **Cache sharing and invalidation:** Verify in `internal/board/loader_test.go` and `internal/web/slips_unit_test.go`
  that `LoadWeek` misses once per `(weekID, homeBook, includeAlts)`, hits across pick board, slip view, research
  explore, and search autofill, isolates `Mine` overlays across two concurrent viewers, and invalidates immediately when
  `Store.UpsertOdds` advances `Store.OddsVersion()`.
- **Concurrent refresh race:** Verify under `-race` that concurrent `LoadWeek` calls during `UpsertOdds` never cache
  stale rows under a newer `OddsVersion` and never mutate a shared backing slice.
- **Scoped single-game reads:** Verify `LoadGame` returns rows and `Odds` for one game using `GameByID`/`OddsForGame`
  without populating or mutating `weekBoardCache` (`CacheStats()` stays `0, 0`), preserves started-game rows when
  `Now.IsZero()` (`games.go` `props`), and loads `SignalGames` + `SlipLegs` player IDs when cross-game slip legs are
  present (`pickDetailData`).
- **Unified suggestions:** Verify `board.Suggestions` returns identical results to `SelectHighlights` when
  `TargetLegs == 0` (including fit-ranked and `SameGameOnly` modes) and identical results to `OptimizeParlays` when
  `TargetLegs` is in `[2, 6]`.

## Risks

- **Shared backing-slice mutation:** If any caller or helper mutates a pointer field inside a `Row` returned from
  `LoadWeek` (e.g., `Row.DK`, `Row.FD`, `Row.Line`), it could corrupt cached base rows for other viewers. Mitigation:
  `OverlayMine` and `ScoreRows` only replace top-level struct fields or allocate fresh pointers; add a test asserting
  cached base rows remain unchanged after overlay and scoring.
- **Nil `Dependencies.Board` in direct handler unit tests:** Tests constructing `&slipHandlers{deps: Dependencies{...}}`
  directly without calling `NewWithDeps` could panic on a nil `deps.Board`. Mitigation: either initialize `Board` in a
  small helper on `Dependencies` (or in those test fixtures) so direct handler tests stay safe.
- **Subtle signal-scope drift on `pickDetailData`:** If `SignalGames` or `SlipLegs` is omitted when a slip has legs in
  other games, fit ranking silently degrades. Mitigation: cover multi-game slip fit ranking in both `loader_test.go` and
  `pickDetailData` tests.

## TODO

### Phase 1: Add `board.Loader` and unified `board.Suggestions`

Complexity: medium (Coordinates SQLite store reads, `OddsVersion` concurrency checks, viewer-independent row cloning,
and cross-game slip-leg signal loading inside `internal/board`.)

Risk: medium (Cache key, invalidation, or backing-slice mutation bugs would leak stale odds or picks across viewers;
covered by direct unit and `-race` tests against in-memory SQLite.)

- [x] Implement `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`) in `internal/board/loader.go` with
      `OddsVersion`-keyed week caching `(weekID, homeBook, includeAlts)`, viewer-independent row isolation, scoped
      single-game queries (`GameByID`, `OddsForGame`, two-team `RosterForTeams`), and cross-game `SignalGames` +
      `SlipLegs` signal loading, plus unit and `-race` tests in `internal/board/loader_test.go`.
- [x] Implement `board.Suggestions` and `SuggestionOptions` in `internal/board/suggestions.go` dispatching between
      `SelectHighlights` (`TargetLegs == 0`) and `OptimizeParlays` (`TargetLegs > 0`), with unit tests in
      `internal/board/suggestions_test.go` covering auto highlights, fit-ranked highlights, same-game highlights, and
      2–6 leg parlay optimization.

### Phase 2: Wire `board.Loader` into `internal/web` and migrate Pick Board and Slip handlers

Complexity: medium (Replaces `pickBoardCache` on `slipHandlers` and migrates Pick Board full-page, slate, detail,
line-swap, and Slip highlight/split-line handlers while preserving HTMX partial query scoping and cross-game fit
signals.)

Risk: medium (Pick Board and Slip views are the primary interactive surfaces; regressions in drift overlay, partial
swaps, or cache invalidation affect every pick flow, verified by migrated cache and handler tests.)

- [x] Add `Board *board.Loader` to `web.Dependencies` (auto-initialized in `NewWithDeps` when `Store != nil`), remove
      `pickBoardCache` from `internal/web/slips.go` and `internal/web/pick.go`, and migrate `pickPageData`,
      `pickSlateData`, `pickResults`, `pickDockData`, `pickDetailData`, `pickPairRow`, and `gameHighlightsView` to
      `Loader.LoadWeek`, `Loader.LoadGame`, and `board.Suggestions`, updating the cache hit/miss/invalidation tests in
      `internal/web/slips_unit_test.go`.
- [x] Migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in `internal/web/slips.go` to
      `Loader.LoadWeek` and `board.Suggestions`, adding a test in `internal/web/slips_unit_test.go` confirming Slip
      views reuse the week board cached by Pick Board without extra `OddsForWeek` reads.

### Phase 3: Migrate Research, Games, Player, and Suggest handlers

Complexity: low (Pattern-following migration of four remaining web handlers onto the already-tested `LoadWeek` and
`LoadGame` seams.)

Risk: low (Localized handler swaps with clear behavioral parity; existing route tests and compiler checks catch contract
drift.)

- [x] Migrate `buildExplore` and `loadBetResearch` in `internal/web/research.go` and `props` in `internal/web/games.go`
      to `Loader.LoadWeek` and `Loader.LoadGame` (preserving zero-time started-game props in `props` and scoped
      single-game reads in `loadBetResearch`), with handler tests verifying shared cache hits and single-game scoping.
- [x] Migrate `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (`IncludeAlts: true`,
  `WithSignals: true`) and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `Loader.LoadWeek`,
  removing redundant odds/roster/signal glue and verifying player-line and suggest handler tests pass.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
