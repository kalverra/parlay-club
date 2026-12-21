---
id: adr-deepen-research-module
title: Extract deep research module from web handlers
type: decision
summary: Extract deep research module from web handlers
area: board-and-research
touched:
    - internal/research
    - internal/web
closed: "2026-12-21"
builds_on:
    - adr-unified-market-catalog
---

# Extract deep research module from web handlers

## Context

The web handler layer holds nearly 5,000 lines of research and player-line logic mixed straight into HTTP handlers and
template view builders. Multi-book price comparison, two-way de-vigging, deterministic thesis and driver synthesis
(including Signal vs. noise, role and usage, weather, injury, and matchup context), weekly stats fallback, historical
last-five line and weather matching, and player-line board assembly all live inside web handlers alongside URL builders,
query parsing, and HTML rendering.

That coupling hurts every time we touch research. Developers and agents must wade through thousands of lines of HTTP
plumbing and template structs just to change a pricing rule, adjust a driver, or debug a fallback chart. Unit tests for
pure research logic have to construct web handler structs and template views instead of testing domain behavior
directly. Other surfaces—such as standalone player pages, slip-scoped pick views, inline bet previews, and full bet
research sheets—cannot reuse research logic without going through web handler internals.

## Goals and non-goals

**Why now:** Recent features—Signal vs. noise drivers, exact-line alternates, multi-touchdown tiers, and historical
last-five weather and line context—keep piling domain logic into the web layer. Extracting a deep research module right
after the unified market catalog lands keeps market metadata in one place and stops the web layer from growing further.

**Goals:**

- Move all research domain logic—multi-book pricing and de-vigging, thesis and driver synthesis, weekly stats fallback,
  historical last-five line and weather matching, game injury and prop-match loading, and player-line assembly—into a
  dedicated research module behind cohesive Bet, Player, and Game entry points.
- Keep HTTP query parsing, route and chip URL construction, CSRF and HTMX handling, and template view mapping in the web
  layer as thin adapters.
- Preserve every existing rendered page, partial, **Hit chance**, **Price tag**, **Fair reference** calculation, and
  read-only cache guarantee (no paid sportsbook syncs on research reads).
- Move unit tests for pricing, drivers, weekly stats fallback, and historical chart matching into the research module so
  they run directly against domain outputs while web tests cover HTTP and HTML rendering.

**Non-goals:**

- Changing research UI copy, layout, routes, or HTML structure.
- Adding new data sources, new drivers, or changing how **Hit chance**, **Price tag**, or **Fair reference** values are
  computed.
- Refactoring the explorer chip bars, search autofill, or pick-board handlers outside the research and player-line
  seams.

## Decision

Extract a deep research module that owns cached data assembly, pricing math, thesis and driver synthesis, weekly stats
fallback, and historical chart matching behind narrow Bet, Player, and Game entry points, leaving the web layer to parse
requests and map domain results into template views.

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
  RES["Research module<br/>(Bet, Player, Game entry points)"]
  DOMAIN["Board, Analyzer, Parlay, Store,<br/>Unified market catalog"]

  WEB -->|"domain requests"| RES
  RES -->|"domain reports"| WEB
  RES --> DOMAIN
```

This beats splitting the web code into several handler files inside the web package, which would keep domain logic
coupled to HTTP structs and template views and prevent clean unit testing or reuse outside the web layer. It also beats
creating many tiny single-function helper packages, which would scatter the shared research pipeline across shallow
boundaries instead of hiding its complexity behind three cohesive entry points.

**Complexity (`medium`):** The extraction spans several internal packages and coordinates multi-book pricing, exact-line
filtering, weekly stats fallback, historical game matching, and player-versus-game driver synthesis, so the worker must
hold cross-module contracts in context without drifting.

**Risk (`medium`):** The change rewires the main bet, player, game, and player-line research surfaces, where subtle
fallback ordering or formatting differences can slip past compilation; migrated domain unit tests and the existing HTTP
integration test suite catch behavioral regressions.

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
