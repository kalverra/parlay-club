# Close-out

## Overview

### Before

```mermaid
flowchart TD
  HTTP["Web handlers<br/>(HTTP, URLs, templates)"]
  MIX["Research & player handlers<br/>(HTTP + pricing + drivers +<br/>NFLverse fallback + L5 matching)"]
  DOMAIN["Board, Analyzer, Parlay, Store"]

  HTTP --> MIX
  MIX --> DOMAIN
```

### After

```mermaid
flowchart TD
  WEB["Thin web handlers<br/>(HTTP, URLs, chips, view mapping)"]
  RES["internal/research<br/>(Service: LoadBet, LoadPlayer, LoadGame,<br/>LoadPlayerLines, ProbePlayerGame)"]
  DOMAIN["Board, Analyzer, Parlay, Store,<br/>Unified market catalog"]

  WEB -->|"domain requests"| RES
  RES -->|"domain reports"| WEB
  RES --> DOMAIN
```

## Consequences

- **Easier:** Testing pricing, de-vigging, thesis/driver synthesis, NFLverse fallback, and L5 chart matching directly against domain structs without HTTP or template setup.
- **Easier:** Reusing research logic across standalone player pages, slip pick views, inline bet previews, and full bet research sheets behind one `research.Service`.
- **Easier:** Enforcing the read-only cache boundary structurally, because `internal/research` imports neither `net/http` nor `internal/refresh`.
- **Easier:** Avoiding duplicate SQLite queries on slip player pages, since `LoadPlayerLines` returns `AllGames` and `Rows` alongside `board.PlayerLinesView`.
- **Harder:** Adding or changing a displayed research field now requires updating both the domain report in `internal/research` and the view mapping in `internal/web`.
- **Revisit:** Trimming view-mapping and URL-building code in `internal/web/research.go` (down from 4,344 to 1,935 lines) if new research surfaces keep growing that file.

## Alternatives considered

- **Splitting handlers across more files inside `internal/web`:** Rejected because domain logic would stay coupled to HTTP structs and template views, blocking direct unit tests and reuse outside the web layer.
- **Creating many small single-function helper packages:** Rejected because it would scatter one cohesive pipeline across shallow boundaries instead of hiding complexity behind `research.Service`.
- **Keeping duplicated market lists inside `internal/research`:** Rejected in favor of reading `PlayerPropIDs`, `CategoryOf`, `BoxStats`, and `PlayerStat` from `internal/market` so market metadata stays in one place.

## Implementation notes

- `BetPricing` stores raw numeric odds and `*float64` lines (plus `HasDevig`/`DevigFairProb`), leaving `internal/web` to format American odds, implied chances, and human implied text.
- `PlayerReport` owns defense-rank tiering via `DefRank`/`RankTier` (`OppOverallDef`, `OppPosDef`, and chart bars); `internal/web` maps semantic tiers to CSS classes in a single `mapDefRankBadge` helper.
- When `report.HasGame` is false, `internal/web` passes a `nil` analyzed-games map to `relatedBetCards` so `board.Explore` does not grade related rows against a zero-value `analyzer.Game`.
- `abbreviatePlayerName` stayed in `internal/web/pick.go` because game-card top-player summaries still call it there.
- `TestExpandedMarketsResearchNFLverseAndOptions` moved from `internal/web/market_wiring_unit_test.go` into `internal/research/player_test.go` because it exercises moved unexported market and NFLverse helpers directly.
- The HTML template-rendering assertion from `TestLastFiveChartWeatherAndHistoricalLines` was dropped during migration to `internal/research/charts_test.go`, since `internal/research` does not render templates.
- `LoadGame` still upserts newly resolved `db.PlayerMatch` rows on read, matching prior behavior.
- `researchHandlers` and `playerHandlers` fall back to `research.New(h.deps.Store, h.deps.Now, h.deps.Logger)` when `h.deps.Research` is nil so existing handler tests keep working without extra setup.

## Follow-ups

None.
