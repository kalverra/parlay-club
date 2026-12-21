# Design: Unified market catalog

## Key decisions

- **Approach:** Add a pure, stdlib-only `internal/market` package holding one declarative `Spec` registry for all 27
  canonical markets plus `OTHER`, and migrate `internal/db`, `internal/ingest/odds`, `internal/grader`,
  `internal/analyzer`, `internal/board`, `internal/progress`, `internal/web`, `internal/seed`, and `internal/eval/picks`
  to query it. Keep `internal/market` zero-I/O with no internal imports so every package can import it without cycles;
  express box-score stat extraction against a pure `market.BoxStats` value struct adapted from `espn.PlayerBoxStats` in
  `internal/grader`.
- **Touches:** Adds `internal/market`; refactors market metadata lookups in `internal/db/odds.go`,
  `internal/ingest/odds/props.go`, `internal/ingest/odds/lines.go`, `internal/grader/grader.go`,
  `internal/analyzer/rules.go`, `internal/analyzer/combo_rules.go`, `internal/board/board.go`,
  `internal/progress/props.go`, `internal/web/protection.go`, `internal/web/games.go`, `internal/web/research.go`,
  `internal/seed/seed.go`, and `internal/eval/picks/types.go`. Must NOT change SQLite schema, stored market strings, The
  Odds API's 10-market fallback list, `TARGETS` exclusion from Odds API enrichment, UI labels/ranks, or `progress`
  probability-model math (`cv`, `monotonic`, `scriptMultiplier`).
- **Done when:** All 15+ duplicate market switches across the nine packages delegate to `internal/market`; a
  completeness test in `internal/market` enforces every required field across all 27 markets; the Construction linter
  flags duplicate selections, duplicate milestones, and opposite sides across all 23 player prop markets (fixing the
  14-market drift in `internal/analyzer/rules.go`); and the full Go test suite passes with zero behavior regressions on
  existing board, odds, grader, progress, web, seed, and eval tests.

## Context

Today, canonical market identifiers (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, `OTHER`, and 23 player prop codes) and their
attributes are duplicated across nine packages:

- `internal/db/odds.go`: `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, `IsPropLeg`.
- `internal/ingest/odds/lines.go` and `props.go`: 27 `Market*` constants, `eventPropsMarkets` (10 markets),
  `propsMarkets` (Parlay API bulk query), `propMarketAliases` (80+ alias keys), `apiMarketKeys` (`APIMarketKey`,
  omitting `TARGETS`).
- `internal/grader/grader.go`: `PlayerMarketStat`, `AnytimeTDCount`, `GradeLeg` dispatch.
- `internal/analyzer/rules.go` and `combo_rules.go`: 28 local `market*` constants, `MatchupDefenseRank`, and
  `isPlayerPropMarket` (which lists only 7 of 23 player props, leaving `isComboPlayerPropMarket` blind to the 14 newer
  markets in `isDuplicateSelection`, `isDuplicatePlayerMilestone`, and `isOppositeSameMarket`).
- `internal/board/board.go`: `categoryFor`, `marketSectionHeading`, `marketRank`, `lineProminenceScore`.
- `internal/progress/props.go`: `propSegmentUnit`.
- `internal/web/games.go`, `protection.go`, `research.go`: `propMarketRank` (exact duplicate of `board.marketRank` for
  player props), `isProtectionEligibleLeg`, `inferLegPosition`, `buildMarketOptions` standard order.
- `internal/seed/seed.go`: `knownMarket`.
- `internal/eval/picks/types.go`: 27 `Market*` constants, `isValidMarket`, `isPlayerPropMarket`, `isTeamMarket`.

### Before

```mermaid
flowchart LR
  DB["internal/db<br/>IsPlayerMarket, MarketLabel"]
  ODDS["internal/ingest/odds<br/>constants, aliases, apiMarketKeys"]
  GRADER["internal/grader<br/>PlayerMarketStat"] --> DB
  GRADER --> ESPN["internal/ingest/espn"]
  ANALYZER["internal/analyzer<br/>MatchupDefenseRank, stale isPlayerPropMarket"] --> DB
  BOARD["internal/board<br/>categoryFor, heading, marketRank, prominence"] --> DB
  PROGRESS["internal/progress<br/>propSegmentUnit"] --> DB
  PROGRESS --> GRADER
  WEB["internal/web<br/>propMarketRank, protection, research order"] --> DB
  SEED["internal/seed<br/>knownMarket"] --> DB
  PICKS["internal/eval/picks<br/>Market* constants, validators"] --> DB
```

Constraints:

- `internal/market` must remain pure and zero-I/O, importing only the Go standard library so `internal/db`,
  `internal/ingest/odds`, `internal/ingest/espn`, `internal/grader`, `internal/analyzer`, `internal/board`,
  `internal/progress`, `internal/web`, `internal/seed`, `internal/eval/picks`, and `internal/refresh` can all import it
  without cycles.
- `internal/db.IsPlayerMarket` and `internal/db.MarketLabel` are called across `internal/refresh`, `internal/web`,
  `internal/board`, and existing tests; keeping them as 1-line forwarding wrappers to `internal/market` keeps migration
  incremental and avoids churn in unrelated call sites.
- The Odds API bills 1 credit per returned market on a 500-credit monthly budget: `OddsAPIFallback` must stay strictly
  pinned to the existing 10 markets (`team_totals` + 9 core props), and `TARGETS` must keep `OddsAPIKey == ""` so
  lock-time enrichment never requests an unsupported market.

## Approach

Create `internal/market` as a leaf package containing a single authoritative `[]Spec` table indexed at `init()` into
read-only lookup maps.

### Core types and API (`internal/market`)

```go
package market

// Canonical market IDs (string constants so stored SQLite/JSON values stay unchanged).
const (
	Spread         = "SPREAD"
	ML             = "ML"
	Total          = "TOTAL"
	TeamTotal      = "TEAM_TOTAL"
	Other          = "OTHER"
	PassYds        = "PASS_YDS"
	PassTDs        = "PASS_TDS"
	PassComp       = "PASS_COMP"
	PassAtt        = "PASS_ATT"
	PassInt        = "PASS_INT"
	PassRushYds    = "PASS_RUSH_YDS"
	RushYds        = "RUSH_YDS"
	RushAtt        = "RUSH_ATT"
	RushRecYds     = "RUSH_REC_YDS"
	LongestRush    = "LONGEST_RUSH"
	RushTDs        = "RUSH_TDS"
	RecYds         = "REC_YDS"
	Receptions     = "RECEPTIONS"
	Targets        = "TARGETS"
	LongestRec     = "LONGEST_REC"
	RecTDs         = "REC_TDS"
	AnytimeTD      = "ANYTIME_TD"
	KickerPts      = "KICKER_PTS"
	FGMade         = "FG_MADE"
	XPMade         = "XP_MADE"
	Sacks          = "SACKS"
	SoloTackles    = "SOLO_TACKLES"
	TacklesAssists = "TACKLES_ASSISTS"
)

type Kind string

const (
	KindGameLine   Kind = "game_line"
	KindTeamProp   Kind = "team_prop"
	KindPlayerProp Kind = "player_prop"
	KindOther      Kind = "other"
)

type Category string

const (
	CategoryLines      Category = "lines"
	CategoryTeamTotals Category = "team_totals"
	CategoryPassing    Category = "passing"
	CategoryRushing    Category = "rushing"
	CategoryReceiving  Category = "receiving"
	CategoryTDs        Category = "tds"
	CategoryKicking    Category = "kicking"
	CategoryDefense    Category = "defense"
)

type EPASplit string

const (
	EPASplitNone EPASplit = ""
	EPASplitPass EPASplit = "pass"
	EPASplitRush EPASplit = "rush"
)

// BoxStats is the pure numeric slice of a player's box score needed to grade
// any player prop market without importing internal/ingest/espn.
type BoxStats struct {
	PassingYards, PassingTDs, Completions, PassingAttempts, Interceptions int
	RushingYards, RushingAttempts, LongRushing, RushingTDs                int
	ReceivingYards, Receptions, Targets, LongReception, ReceivingTDs      int
	OtherTDs                                                              int
	TotalKickingPoints, FieldGoalsMade, ExtraPointsMade                   int
	Sacks                                                                 float64
	SoloTackles, TotalTackles                                             int
}

type Spec struct {
	ID                  string
	Kind                Kind
	Category            Category
	ShortLabel          string               // e.g. "Pass Yds"; "" for game lines/OTHER
	SectionHeading      string               // e.g. "Passing Yards O/U"
	DisplayRank         int                  // canonical order (0..62; unknown -> 99)
	ProminenceScale     float64              // board popularity line scale (0 when implied-prob based)
	SegmentUnit         float64              // live progress bar unit (0 when non-segmented)
	HighLineThreshold   float64              // optional threshold (e.g. 250 for PASS_YDS/PASS_RUSH_YDS)
	HighLineSegmentUnit float64              // optional segment unit at/above HighLineThreshold (50)
	DefenseEPASplit     EPASplit             // "pass", "rush", or ""
	InferredPosition    string               // "QB", "RB", "K", or ""
	ProtectionSide      string               // "OVER", "YES", or "" (ineligible)
	OddsAPIKey          string               // canonical Odds API key ("" when unsupported, e.g. TARGETS)
	OddsAPIFallback     bool                 // true only for the 10 per-event fallback markets
	ParlayRequestKeys   []string             // keys sent to Parlay API /props
	ParlayAliases       []string             // all canonical + book alias keys accepted on parse
	ExtractStat         func(BoxStats) float64 // non-nil for every KindPlayerProp
}
```

Key exported functions in `internal/market`:

- `Lookup(id string) (Spec, bool)` — trims/uppercases `id` and returns its `Spec`.
- `All() []Spec` and `PlayerPropIDs() []string` — deterministic slices ordered by `DisplayRank` (used by completeness
  tests and `web.buildMarketOptions`).
- `IsKnown(id string) bool`, `IsPlayer(id string) bool`, `IsProp(id string) bool`, `IsTeam(id string) bool`.
- `ShortLabel(id string) string`, `SectionHeading(id string) string`, `CategoryOf(id string) Category`,
  `DisplayRank(id string) int`, `ProminenceScale(id string) float64`.
- `ProgressSegmentUnit(id string, line float64) (float64, bool)`.
- `DefenseEPASplit(id string) EPASplit`, `InferredPosition(id string) string`,
  `IsProtectionEligible(id, side string) bool`.
- `OddsAPIKey(id string) (string, bool)`, `OddsAPIFallbackKeys() []string`, `ParlayPropsRequestParam() string`,
  `ResolvePropAlias(rawKey string) (string, bool)`.
- `AnytimeTDCount(stats BoxStats) int`, `PlayerStat(id string, stats BoxStats) (float64, bool)`.

### Package dependency flow

### Before

```mermaid
flowchart TD
  subgraph Duplicated["9 packages each own partial market tables"]
    DB["internal/db"]
    ODDS["internal/ingest/odds"]
    GRADER["internal/grader"]
    ANALYZER["internal/analyzer"]
    BOARD["internal/board"]
    PROGRESS["internal/progress"]
    WEB["internal/web"]
    SEED["internal/seed"]
    PICKS["internal/eval/picks"]
  end
```

### After

```mermaid
flowchart TD
  M["internal/market<br/>(stdlib only, zero I/O)"]
  DB["internal/db<br/>thin IsPlayerMarket/MarketLabel wrappers"] --> M
  ODDS["internal/ingest/odds<br/>aliases, request keys, APIMarketKey"] --> M
  GRADER["internal/grader<br/>espn.PlayerBoxStats -> market.BoxStats"] --> M
  ANALYZER["internal/analyzer<br/>MatchupDefenseRank + all 23 props linted"] --> M
  BOARD["internal/board<br/>category, heading, rank, prominence"] --> M
  PROGRESS["internal/progress<br/>propSegmentUnit"] --> M
  WEB["internal/web<br/>rank, protection, position, research options"] --> M
  SEED["internal/seed<br/>knownMarket"] --> M
  PICKS["internal/eval/picks<br/>constants + validators"] --> M
```

### Per-package migration details

1. **`internal/db/odds.go`**: `IsPlayerMarket` delegates to `market.IsPlayer`; `MarketLabel` delegates to
   `market.ShortLabel`; `IsPropRow` and `IsPropLeg` use `market.IsProp`.
2. **`internal/ingest/odds/lines.go` and `props.go`**: Re-export `Market*` constants from `market.*` (preserving
   existing exported constant names for external callers/tests). Replace `eventPropsMarkets`, `propsMarkets`,
   `propMarketAliases`, and `apiMarketKeys` with `market.OddsAPIFallbackKeys()`, `market.ParlayPropsRequestParam()`,
   `market.ResolvePropAlias`, and `market.OddsAPIKey`.
3. **`internal/grader/grader.go`**: Add a small helper `toMarketBoxStats(p espn.PlayerBoxStats) market.BoxStats`.
   `PlayerMarketStat` and `AnytimeTDCount` delegate to `market.PlayerStat` and `market.AnytimeTDCount`. `GradeLeg`
   dispatches player props via `market.IsPlayer`.
4. **`internal/analyzer/rules.go` and `combo_rules.go`**: Replace the 28 local `market*` constants with `market.*`.
   Replace `MatchupDefenseRank` switch with `market.DefenseEPASplit`. Replace `isPlayerPropMarket` and
   `isComboPlayerPropMarket` with `market.IsPlayer`, fixing the active 14-market drift so `isDuplicateSelection`,
   `isDuplicatePlayerMilestone`, and `isOppositeSameMarket` cover all 23 player props.
5. **`internal/board/board.go`**: `categoryFor` maps `market.CategoryOf(m)` to `board.Category` (same underlying
   strings); `marketSectionHeading`, `marketRank`, and `lineProminenceScore` delegate to `market.SectionHeading`,
   `market.DisplayRank`, and `market.ProminenceScale`.
6. **`internal/progress/props.go`**: `propSegmentUnit` delegates to `market.ProgressSegmentUnit`. Leave `propSpecs`
   (`cv`, `monotonic`, unit) and `situation.go` multipliers in `internal/progress` because they are live-probability
   model parameters rather than market catalog metadata.
7. **`internal/web/protection.go`, `games.go`, `research.go`**: `isProtectionEligibleLeg` delegates to
   `market.IsProtectionEligible`; `inferLegPosition` delegates to `market.InferredPosition`; `propMarketRank` delegates
   to `market.DisplayRank`; `buildMarketOptions` iterates `market.PlayerPropIDs()`.
8. **`internal/seed/seed.go`**: `knownMarket` delegates to `market.IsKnown`.
9. **`internal/eval/picks/types.go`**: Alias `Market*` constants to `market.*`; `isPlayerPropMarket`, `isTeamMarket`,
   and `isValidMarket` delegate to `market.IsPlayer`, `market.IsTeam`, and `market.IsKnown` (excluding `OTHER`).

### Trade-offs and rejected options

- **Importing `espn.PlayerBoxStats` into `internal/market`**: Rejected because `internal/ingest/espn` contains HTTP
  fetchers and parsing logic; importing it would violate `internal/market`'s zero-I/O leaf boundary and block
  `internal/ingest/espn` from ever importing `internal/market`. A 21-field `market.BoxStats` value struct keeps
  `internal/market` stdlib-only and keeps the stat formulas inside the catalog table.
- **Moving `progress.propSpecs` or `analyzer.baselineHold` into `internal/market`**: Rejected because `cv`, `monotonic`,
  and baseline hold percentages are model tuning parameters owned by their respective engines, not shared catalog
  metadata.
- **Removing `db.IsPlayerMarket` / `db.MarketLabel` exports**: Rejected to keep diffs focused; 1-line forwarding
  wrappers eliminate duplication without forcing churn across unrelated `refresh` and `web` handlers.

## Verification

- **Catalog completeness & invariants (`internal/market/catalog_test.go`)**: Verify every registered `Spec` has unique
  ID and `DisplayRank`; every `KindPlayerProp` (all 23) has non-empty `ShortLabel`, `SectionHeading`, `Category`,
  `ProtectionSide`, `ParlayRequestKeys`, `ParlayAliases`, `ProgressSegmentUnit`, and non-nil `ExtractStat`; no two
  markets claim the same Parlay alias key; `OddsAPIFallbackKeys()` matches the exact 10-market Odds API fallback set;
  `OddsAPIKey(market.Targets)` returns `("", false)`.
- **Construction linter drift fix (`internal/analyzer/combo_rules_test.go`)**: Verify duplicate selection, duplicate
  player milestone, and opposite-side Over/Under checks fire for the 14 previously missed player prop markets (e.g.
  `PASS_COMP`, `PASS_RUSH_YDS`, `TARGETS`, `FG_MADE`, `SACKS`, `TACKLES_ASSISTS`).
- **Provider & grading parity**: Verify `odds.APIMarketKey`, `odds.ParsePropsJSON`, `odds.EventProps` query market list,
  `grader.GradeLeg` / `grader.PlayerMarketStat`, `board.Build` / `board.Detail`, `progress` segment units, `web`
  protection/rank/research options, `seed.Load`, and `eval/picks` CSV parsing produce identical results before and after
  migration.
- **Standard suite & lint**: `go test ./... && golangci-lint run` (or `make check`).

## Risks

- **Alias or request-key regression in `internal/ingest/odds`**: Dropping a Parlay API alias key or changing the
  `eventPropsMarkets` list could silently skip incoming props or increase Odds API credit spend. Mitigated by
  snapshot-style unit tests in `internal/market` and existing `internal/ingest/odds/props_test.go` coverage asserting
  exact alias mappings, `TARGETS` exclusion, and exact 10-market fallback keys.
- **Subtle display rank or label mismatch**: If `DisplayRank` or `SectionHeading` diverges from existing `board` or
  `web` expectations, board grouping or pill order shifts. Mitigated by preserving exact numeric ranks (0..62) and
  verifying with existing `internal/board/board_test.go` and `internal/web/market_wiring_unit_test.go`.
- **Unexpected Construction linter findings on existing fixtures**: Fixing `isPlayerPropMarket` to cover all 23 props
  means any existing analyzer test fixture that accidentally placed duplicate or opposite legs on one of the 14 newer
  markets will now surface a Red finding. Mitigated by running `go test ./internal/analyzer/...` immediately in that
  phase and inspecting any affected fixture.

## TODO

### Phase 1: Create `internal/market` catalog and wire `internal/db`

Complexity: medium (Establishes the full 27-market registry, all provider alias/enrichment mappings, box-score stat
extractors, and zero-I/O leaf boundary that every downstream package relies on.)

Risk: low (New leaf package plus 1-line delegation in `internal/db`, with exhaustive unit tests and existing `db` tests
catching any mismatch immediately.)

- [x] Create `internal/market` with canonical IDs, `Kind`, `Category`, `EPASplit`, `BoxStats`, `Spec` registry,
      lookup/query helpers, provider alias/enrichment helpers, segment unit & protection helpers, and comprehensive
      completeness/invariant tests in `internal/market/catalog_test.go`.
- [x] Delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` in `internal/db/odds.go` to
      `internal/market` and verify `internal/db` tests pass unchanged.

### Phase 2: Migrate `internal/ingest/odds` and `internal/grader`

Complexity: medium (Replaces 80+ provider alias entries, Parlay/Odds API query builders, and box-score stat extraction
while preserving credit-cap invariants and `espn.PlayerBoxStats` adaptation.)

Risk: medium (Mistakes in alias keys or Odds API fallback filtering can silently drop props or spend extra credits and
are verified primarily through unit tests and mock payloads.)

- [x] Migrate `internal/ingest/odds/lines.go` and `internal/ingest/odds/props.go` (`Market*` constants,
      `eventPropsMarkets`, `propsMarkets`, `propMarketAliases`, `APIMarketKey`) to `internal/market`, keeping the
      10-market Odds API fallback and `TARGETS` exclusion exact, and verify with `internal/ingest/odds` tests.
- [x] Migrate `internal/grader/grader.go` (`GradeLeg`, `PlayerMarketStat`, `AnytimeTDCount`) to adapt
      `espn.PlayerBoxStats` to `market.BoxStats` and delegate to `internal/market`, verifying with `internal/grader`
      tests.

### Phase 3: Migrate `internal/analyzer` and `internal/progress`

Complexity: medium (Replaces local market constants, defense EPA split, and progress segment units while fixing the
active 14-market Construction linter drift across combo rules.)

Risk: medium (Broadening `isPlayerPropMarket` / `isComboPlayerPropMarket` from 9 to all 23 player props changes live
Construction linter behavior for 14 markets and requires verifying all combo rules and existing test fixtures.)

- [x] Migrate `internal/analyzer/rules.go` and `internal/analyzer/combo_rules.go` to `internal/market`
      (`MatchupDefenseRank`, constants, and replacing `isPlayerPropMarket` / `isComboPlayerPropMarket` with
      `market.IsPlayer`), adding regression tests in `internal/analyzer/combo_rules_test.go` covering duplicate
      selection, duplicate milestone, and opposite-side findings on the 14 previously missed prop markets.
- [x] Migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to `internal/market` (keeping
      live-probability `propSpecs` and situational multipliers in `internal/progress`) and verify with
      `internal/progress` tests.

### Phase 4: Migrate `internal/board`, `internal/web`, `internal/seed`, and `internal/eval/picks`

Complexity: low (Straightforward delegation of existing display, protection, position, and validation switches to the
established `internal/market` helpers with clear existing patterns.)

Risk: low (Changes are strictly mechanical with strong existing unit coverage in `board_test.go`,
`market_wiring_unit_test.go`, `seed_test.go`, and `eval/picks` tests.)

- [x] Migrate `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in
      `internal/board/board.go` to `internal/market` and verify `internal/board` tests pass unchanged.
- [x] Migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and `inferLegPosition`
      (`internal/web/protection.go`), and `buildMarketOptions` (`internal/web/research.go`) to `internal/market`,
      verifying `internal/web` tests pass unchanged.
- [x] Migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in `internal/eval/picks/types.go`
      to `internal/market`, verifying `internal/seed` and `internal/eval/picks` tests pass unchanged.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
