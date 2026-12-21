---
slug: deepen-research-module
status: implementing
created: "2026-12-21"
depends_on:
    - unified-market-catalog
area: board-and-research
complexity: medium
risk: medium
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
