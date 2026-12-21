# Design: Extract deep internal/research module from web handlers

## Key decisions

- **Approach:** Create a deep `internal/research` package centered on `research.Service` with cohesive entry points
  (`LoadBet`, `LoadPlayer`, `LoadGame`, `LoadPlayerLines`, and `ProbePlayerGame`). Move multi-book pricing/de-vigging,
  deterministic thesis and driver synthesis, NFLverse weekly game-log fallback, historical L5 line/weather matching, and
  player-line assembly into `internal/research`. Leave HTTP parsing, URL/href/chip builders, HTMX/CSRF handling, and
  `*View` template mapping in `internal/web/research.go` and `internal/web/player.go`. Ruled out splitting into more
  files inside `internal/web` (leaves domain logic coupled to HTTP and template types) and ruled out fine-grained helper
  packages (creates shallow pass-through wrappers).
- **Touches:** Adds `internal/research` (production code and migrated unit tests), adds `Research *research.Service` to
  `web.Dependencies` in `internal/web/routes.go`, and simplifies `internal/web/research.go`, `internal/web/player.go`,
  and `internal/web/research_unit_test.go`. Routes, HTML templates, CSS, SQLite schema, `internal/analyzer` math, and
  read-only cache guarantees must not change.
- **Done when:** All domain research logic lives in `internal/research` with direct unit tests,
  `internal/web/research.go` and `internal/web/player.go` contain only HTTP/URL/view-mapping glue, and every existing
  HTTP and rendering test in `internal/web/research_test.go` and `internal/web/player_test.go` passes unchanged.

## Context

Today, `internal/web/research.go` (4,344 lines) and `internal/web/player.go` (602 lines) mix HTTP handlers, URL and chip
builders, template view structs, and core domain logic in `package web`:

- **Bet context and pricing (`resolveBetContext`, `buildBetPricing`, `betDevigEdge`):** Reads cached games, odds, and
  roster from `*db.Store`, builds dual-book rows via `internal/board`, grades legs via `internal/analyzer`, compares
  multi-book prices, selects FanDuel/DraftKings snapshot books, and runs two-way de-vigging via `internal/parlay`.
- **Thesis and drivers (`buildBetLineStory`, `buildBetThesis`, `lineContextSignalVsNoise`, `lineContextRoleAndUsage`,
  `lineContextWeather`, `lineContextInjury`, `lineContextMedian`, `lineContextMatchup`, `buildBetPreviewPropBar`):**
  Synthesizes deterministic, non-scoring explanations from `PlayerResearchView`, `TeamBetContextView`, `analyzer.Game`,
  and `analyzer.PlayerStats`.
- **Player research and L5 charts (`loadPlayerResearch`, `buildNFLverseResearchGameLog`, `resolveMarketAndLine`,
  `populateMatchupContext`, `populateNFLverseResearch`, `loadPlayerChartContext`, `loadOppDefenseChartContext`,
  `buildPlayerChart`, `buildOppDefenseChart`, `buildUsageTiles`):** Combines ESPN game logs with NFLverse weekly
  fallback, resolves active market and comparison line, loads matchup and opponent-defense signals, and matches
  historical L5 games to cached weather and home-book/median prop lines.
- **Game research (`loadGameResearch`, `buildInjuryViews`):** Loads game roster options, merges ESPN and roster injuries
  via `analyzer.MergeGameInjuries`, resolves sportsbook prop names via `db.NewBatchPlayerResolver` with NFLverse
  aliases, and persists newly resolved `PlayerMatch` rows.
- **Player lines (`loadStandaloneBody`, `loadSlipPlayer`, `loadProps`, `boardSignalsForPlayer` in
  `internal/web/player.go`):** Loads week/slip games, odds, and roster, builds and scores dual-book rows with alts,
  loads player/team board signals, and calls `board.BuildPlayerLines`.

This change `depends_on: [unified-market-catalog]`. Rather than carrying duplicated hardcoded market lists and labels
across `buildNFLverseResearchGameLog`, `positionPrimaryMarkets`, `defaultResearchMarket`, and `buildMarketOptions`,
`internal/research` will consume market metadata, labels, and position ordering from the unified market catalog.

Invariants that must hold:

- Research reads (`GET /research`, `/research/bet`, `/research/bet/preview`, `/research/games/{id}`,
  `/research/players/{espnID}`, `/players/{playerID}`, `/slips/{id}/pick/players/{playerID}`) read cached SQLite tables
  only and never trigger paid sportsbook syncs. Only `POST /players/{playerID}/props` and
  `POST /research/games/{id}/props` may trigger on-demand prop sync via `web.Refresher`.
- `LoadGame` continues to upsert newly resolved `db.PlayerMatch` rows via `Store.UpsertPlayerMatches` just as
  `loadGameResearch` does today.
- All analyzer output remains deterministic plain Go with no LLM calls, and **Hit chance**, **Price tag**, and
  **Fair reference** values remain identical.

### Before

```mermaid
flowchart TD
  RWEB["internal/web/research.go (4,344 LOC)<br/>handlers + URLs + views +<br/>pricing + drivers + NFLverse + L5 matching"]
  PWEB["internal/web/player.go (602 LOC)<br/>handlers + views +<br/>board/signal assembly"]
  RUT["internal/web/research_unit_test.go<br/>tests web handlers directly"]

  DB["internal/db"]
  BRD["internal/board"]
  ANZ["internal/analyzer"]
  PRL["internal/parlay"]

  RUT --> RWEB
  RWEB --> DB
  RWEB --> BRD
  RWEB --> ANZ
  RWEB --> PRL
  PWEB --> DB
  PWEB --> BRD
  PWEB --> ANZ
```

## Approach

### Package layout and module seam

Create `internal/research` with a single exported `Service` and focused internal files organized by responsibility:

```text
internal/research/
  service.go          // Service struct, New(store, now, logger), shared formatting/helpers
  bet.go              // LoadBet(ctx, BetRequest) -> BetReport, TeamContext
  pricing.go          // BuildPricing, BetPricing, BookQuote, two-way de-vig calculation
  story.go            // BuildLineStory, BetStory, Driver, PropBar, thesis & driver builders
  player.go           // LoadPlayer(ctx, PlayerRequest) -> PlayerReport, NFLverse fallback, matchup, usage tiles
  charts.go           // BarChart, HitBar, historical L5 game/weather/line matching
  game.go             // LoadGame(ctx, gameID) -> GameReport, merged injuries, prop match resolution
  player_lines.go     // LoadPlayerLines, ProbePlayerGame (standalone & slip-scoped player lines)
  *_test.go           // Unit tests migrated from internal/web/research_unit_test.go + new unit coverage
```

`research.Service` takes `*db.Store`, a clock `func() time.Time` (defaulting to `time.Now`), and `zerolog.Logger`,
matching the constructor pattern of `slips.Service` and `pickem.Service`. In `internal/web/routes.go`, add
`Research *research.Service` to `web.Dependencies`; `NewWithDeps` initializes
`deps.Research = research.New(deps.Store, deps.Now, deps.Logger)` whenever `deps.Research == nil && deps.Store != nil`
(just as it defaults `deps.ReplayCache`), and `researchHandlers` / `playerHandlers` provide a `research()` helper that
falls back to constructing a service from `h.deps` so handler-level unit tests keep working without boilerplate.

### After

```mermaid
flowchart TD
  subgraph WEB["internal/web (thin adapters)"]
    WR["research.go<br/>HTTP, query/URL/chip builders,<br/>Bet/Player/Game view mapping"]
    WP["player.go<br/>HTTP, CSRF/props refresh,<br/>PlayerLines view mapping"]
  end

  subgraph RES["internal/research (deep module)"]
    SVC["Service<br/>LoadBet · LoadPlayer · LoadGame<br/>LoadPlayerLines · ProbePlayerGame"]
    PR["pricing.go<br/>multi-book & de-vig"]
    ST["story.go<br/>thesis & drivers"]
    CH["charts.go<br/>NFLverse fallback & L5 context"]
    SVC --> PR
    SVC --> ST
    SVC --> CH
  end

  CAT["unified market catalog"]
  DB["internal/db"]
  BRD["internal/board"]
  ANZ["internal/analyzer"]
  PRL["internal/parlay"]

  WR --> SVC
  WP --> SVC
  RES --> CAT
  RES --> DB
  RES --> BRD
  RES --> ANZ
  RES --> PRL
```

### Cohesive entry points and domain types

All domain types in `internal/research` are free of `net/http`, route paths, CSS classes, and template-only fields (such
as `Href`, `PostURL`, `ReturnURL`, `BackHref`, `OOB`, or `BadgeClass`). The web layer maps semantic values (for example,
`RankTier` or `BarOutcome` enums) to CSS classes and builds all URLs.

1. **Bet research (`LoadBet`):**

   ```go
   type BetRequest struct {
       Selection db.SelectionKey
       WantLine  *float64
       HomeBook  string
   }

   type BetReport struct {
       Missing        bool
       MissingMessage string
       Game           db.Game
       Rows           []board.Row
       Bet            board.Row
       AnalyzedGame   analyzer.Game
       HasGame        bool
       Stats          map[string]analyzer.PlayerStats
       Report         analyzer.LegReport
       Pricing        BetPricing
       Story          BetStory
       PropBar        *PropBar
       Player         *PlayerReport
       TeamContext    *TeamBetContext
   }
   ```

   `LoadBet` encapsulates `resolveBetContext`, `BuildPricing`, `LoadPlayer`/`LoadGame` delegation, `BuildLineStory`, and
   `BuildPropBar`. Both `buildBetResearch` and `buildBetPreview` in `internal/web/research.go` call `LoadBet` and map
   `BetReport` into `BetResearchView` or `BetPreviewView`, attaching `DetailHref`, `AddHref`, `AddSlips`, and `Related`
   cards in `web`.

2. **Player research (`LoadPlayer`):**

   ```go
   type PlayerRequest struct {
       AthleteID string
       LegID     int64
       Market    string
       Line      *float64
       HomeBook  string
   }

   type PlayerReport struct {
       AthleteID        string
       Name             string
       Team             string
       Position         string
       HeadshotURL      string
       TeamLogo         string
       InjuryStatus     string
       GamesPlayed      int
       ActiveMarket     string
       ActiveMarketName string
       ComparisonLine   *float64
       L5Median         *float64
       SeasonMean       *float64
       L5Hits           int
       L5Total          int
       SeasonHits       int
       SeasonTotal      int
       L5Min            *float64
       L5Max            *float64
       PlayerChart      BarChart
       OppDefenseTitle  string
       OppOverallRank   int
       OppPosRank       int
       OppDefenseChart  *BarChart
       Matchup          *MatchupContext
       UsageTiles       []UsageTile
       AvailableMarkets []MarketOption // Market + Label + Active (no Href)
   }
   ```

   `LoadPlayer` encapsulates ESPN game-log parsing, NFLverse weekly game-log fallback, active market/line resolution
   (using the unified market catalog for position primary markets and display order), matchup context, NFLverse research
   signals, usage tiles, and historical L5 game/weather/line matching for both the player chart and opposing defense
   chart. `internal/web/research.go` maps `PlayerReport` to `PlayerResearchView` and adds
   `/research/players/{id}?market=` links plus rank badge CSS classes (`badge-lost`, `badge-void`, `badge-won`).

3. **Game research (`LoadGame`):**

   ```go
   type GameReport struct {
       Game          db.Game
       Injuries      []TeamInjuries
       Matches       []PropMatch
       RosterOptions []RosterOption
       HasProps      bool
   }
   ```

   `LoadGame` reads the game, roster, injuries, player matches, odds, and NFLverse aliases, resolves prop players via
   `db.NewBatchPlayerResolver`, persists new matches, and returns sorted `RosterOptions` and `Matches`.

4. **Player lines (`LoadPlayerLines` and `ProbePlayerGame`):**

   ```go
   type PlayerLinesRequest struct {
       WeekID       int64
       PlayerID     string
       HomeBook     string
       Slip         *db.Slip       // nil for standalone /players/{id}
       Mine         []db.Leg       // viewer's legs when Slip != nil
       AllSlipLegs  []db.Leg       // all slip legs for combo warnings when Slip != nil
       ScoreRows    bool           // true on standalone or open slip
   }

   type PlayerLinesReport struct {
       NotFound bool
       Model    board.PlayerLinesView
       AllGames []db.Game   // returned so web can build PickDockView without re-querying
       Rows     []board.Row // returned so web can build PickDockView without re-querying
   }
   ```

   `LoadPlayerLines` consolidates the duplicated game/odds/roster/board/signal loading in `loadStandaloneBody` and
   `loadSlipPlayer`, while `ProbePlayerGame(ctx, weekID, slip, playerID)` replaces the duplicated probe logic in
   `playerHandlers.loadProps` so `web/player.go` only handles HTTP parsing, `Refresh.SyncGameProps`, and view/dock
   rendering.

### Read-only bet research data flow

```mermaid
sequenceDiagram
  participant H as web.researchHandlers
  participant S as research.Service
  participant DB as db.Store
  participant B as board & analyzer
  participant P as parlay

  H->>S: LoadBet(ctx, BetRequest)
  S->>DB: GameByID, OddsForGame, RosterForTeams
  S->>B: BuildDualBook / BuildDualBookWithAlts
  S->>B: LoadBoardSignals, GradeLeg
  S->>P: DevigTwoWay, ReferencePrice (pricing.go)
  alt Player market
    S->>S: LoadPlayer(ctx, PlayerRequest)
    S->>DB: RosterPlayerByID, PlayerGameLog, NFLverse, GamesByIDs/Weeks, OddsForGamesMarket
  else Game market
    S->>S: LoadGame(ctx, gameID)
    S->>DB: RosterForTeams, PlayerMatches, OddsForGame, Aliases
  end
  S->>S: BuildLineStory & BuildPropBar (story.go)
  S-->>H: BetReport
  H->>H: Map to BetResearchView / BetPreviewView + URLs
```

### Test migration

- Move all 8 tests in `internal/web/research_unit_test.go` into `internal/research`:
  - `TestBuildPlayerResearchViewDetails` -> `internal/research/player_test.go`
  - `TestNFLverseGameLogIncludesRushRecYds` -> `internal/research/player_test.go`
  - `TestBuildUsageTilesByPosition` -> `internal/research/player_test.go`
  - `TestLastFiveChartWeatherAndHistoricalLines` -> `internal/research/charts_test.go`
  - `TestBuildBetLineStoryPlayerProp`, `TestBuildBetLineStoryGameLine`, `TestBuildBetLineStoryPlayerUsageOnlyThesis`,
    `TestLineContextSignalVsNoise` -> `internal/research/story_test.go`
- Add targeted unit tests in `internal/research/pricing_test.go` (multi-book median, home-book sorting,
  FanDuel/DraftKings snapshot ordering, exact-line filtering, two-way de-vig calculation),
  `internal/research/game_test.go` (merged injuries, alias resolution, match persistence), and
  `internal/research/player_lines_test.go` (standalone vs. slip scoping and `ProbePlayerGame`).
- Remove `internal/web/research_unit_test.go` once all its cases live in `internal/research/*_test.go`. Keep all HTTP
  and HTML rendering tests in `internal/web/research_test.go` and `internal/web/player_test.go` intact as end-to-end
  regression checks.

## Verification

- Standard suite and lint:
  `go test ./internal/research/... ./internal/web/... && golangci-lint run ./internal/research/... ./internal/web/...`
  (plus full `go test ./...` at the end of the final phase).
- **Bet research & preview parity:** Verify player-prop and game-market bets return identical **Hit chance**,
  **Price tag**, **Fair reference** de-vig notes, snapshot books (home book first), thesis sentences, driver lists
  (including Signal vs. noise and 5-driver injury-drop cap), and inline prop bar geometry across both primary and
  exact-line alt selections.
- **Player research & L5 context parity:** Verify ESPN game logs, NFLverse fallback when ESPN logs are missing or lack
  the active market, market tab ordering via the unified market catalog, matchup context, usage tiles by position, and
  historical L5 weather + home-book/median closing-line matching for both player and opponent-defense charts.
- **Game research & player lines parity:** Verify merged ESPN + roster injuries, alias-assisted prop player matching and
  `PlayerMatch` upsert, standalone `/players/{id}` and slip-scoped `/slips/{id}/pick/players/{id}` rendering, and
  `POST /players/{id}/props` on-demand sync gating on kicked-off games.
- **Cache-only invariant:** Confirm `internal/research` imports neither `internal/refresh` nor any HTTP client package,
  guaranteeing research reads cannot spend Odds API or Parlay API credits.

## Risks

- **Subtle formatting or ordering drift in view mapping:** Moving domain structs out of `internal/web` introduces a
  mapping layer where number formatting (e.g., `formatNumber`, `formatSignedNumber`, `formatOdds`), driver ordering, or
  bar chronological reversal (`l5Len - 1 - i`) could diverge. Existing HTML assertions in
  `internal/web/research_test.go` and `internal/web/player_test.go` will catch any rendered difference.
- **Duplicate SQLite queries on slip player pages:** `loadSlipPlayer` needs both `AllGames` and `Rows` to render
  `PickDockView`. Returning `AllGames` and `Rows` on `PlayerLinesReport` avoids re-querying SQLite on the hot pick path.
- **Catalog contract coupling:** Because this change depends on `unified-market-catalog`, market ordering and position
  defaults must read from the catalog API settled there rather than re-hardcoding lists; review will check that no
  duplicate market slices remain in `internal/research`.

## TODO

### Phase 1: Scaffold internal/research with Game research and Player lines

Complexity: low (self-contained extraction following the existing `web.Dependencies` service pattern with no
cross-market math)

Risk: low (small blast radius limited to game sheet and player lines; mistakes fail loudly in compilation and existing
`player_test.go` / `research_test.go` HTTP tests)

- [x] Create `internal/research` (`service.go`, `game.go`, `player_lines.go`) with `Service`, `LoadGame`,
  `LoadPlayerLines`, and `ProbePlayerGame`, wire `Research *research.Service` into `web.Dependencies` in
  `internal/web/routes.go`, and add unit tests in `internal/research/game_test.go` and
  `internal/research/player_lines_test.go`.
- [x] Switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`, `loadSlipPlayer`, and
      `loadProps` in `internal/web/player.go` to delegate to `research.Service` and map domain structs to template
      views, keeping all `internal/web/player_test.go` and game-research tests in `internal/web/research_test.go` green.

### Phase 2: Extract Player research, NFLverse fallback, and L5 chart context

Complexity: medium (coordinates ESPN game logs, NFLverse weekly fallback, unified market catalog ordering, historical
week/event game matching, and home-book line preference across `db`, `analyzer`, and catalog seams)

Risk: medium (fallback precedence or L5 chronological bar alignment bugs could subtly alter charts or hit rates;
verified by migrated unit tests and `research_test.go` HTML assertions)

- [x] Move player research assembly (`LoadPlayer`, NFLverse game-log fallback, market/line resolution using the unified
  market catalog, matchup context, usage tiles, and opponent-defense signals) and historical L5 game/weather/line
  matching (`BarChart`, `loadPlayerChartContext`, `loadOppDefenseChartContext`, `resolvePlayerGameLine`) into
  `internal/research/player.go` and `internal/research/charts.go`.
- [x] Update `loadPlayerResearch` in `internal/web/research.go` to call `research.Service.LoadPlayer` and map
      `research.PlayerReport` to `PlayerResearchView` (attaching market tab URLs and rank badge CSS classes), and
      migrate the player research, NFLverse fallback, usage-tile, and L5 chart tests from
      `internal/web/research_unit_test.go` into `internal/research/player_test.go` and
      `internal/research/charts_test.go`.

### Phase 3: Extract Bet context, multi-book pricing, and thesis/driver synthesis

Complexity: medium (coordinates exact-line alt filtering, multi-book pricing pools, two-way de-vigging, and
player-versus-game thesis/driver branching across `board`, `parlay`, and `analyzer`)

Risk: medium (rewires bet research and inline preview across all player-prop and game markets; behavioral parity is
verified by migrated domain tests and the full `research_test.go` HTTP suite)

- [x] Move bet context resolution, multi-book pricing/de-vigging, team bet context, prop bar geometry, and deterministic
      thesis/driver synthesis (including Signal vs. noise, role/usage, out teammates, weather, injury, L5 median, and
      matchup rank) into `internal/research/bet.go`, `internal/research/pricing.go`, and `internal/research/story.go`,
      with unit tests in `internal/research/bet_test.go`, `internal/research/pricing_test.go`, and
      `internal/research/story_test.go`.
- [x] Update `buildBetResearch` and `buildBetPreview` in `internal/web/research.go` to call `research.Service.LoadBet`
      and map `research.BetReport` to `BetResearchView` and `BetPreviewView` (keeping URL/href builders, slip
      preference, and related card links in `internal/web`), migrate the remaining tests out of
      `internal/web/research_unit_test.go` and remove that file, and verify the full test suite passes.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
