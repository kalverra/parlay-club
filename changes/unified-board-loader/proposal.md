---
slug: unified-board-loader
status: implementing
created: "2026-12-21"
depends_on:
    - unified-market-catalog
area: board-and-research
complexity: medium
risk: medium
---

# Unify Pick Board loading, caching, and suggestions

## Context

Five web surfaces—the pick board, the slip view, research explore, game props, and player lines—each stitch together the
same five-step pipeline: load games, load odds, load rosters, build dual-book rows, and load analyzer signals to score
them. Search autofill repeats the first four steps on every keystroke.

Only the pick board has an in-memory week cache, and it is trapped as a private field on the slip handlers. Opening a
slip, exploring bets in research, checking a player's lines, or typing in search autofill bypasses that cache and
re-queries the full week's odds and rosters from SQLite, then rebuilds the same dual-book board rows from scratch.

Two other seams also leak into web handlers:

- **Cross-game signal loading on game details:** When a member opens one game on the pick board, fit ranking needs
  matchup and player signals for every game already on the slip, not just the open game. Today the web handler has to
  remember that rule and manually merge slip games and leg players before loading signals.
- **Split suggestion dispatch:** Slip and game views branch manually between auto highlights and multi-leg parlay
  optimization depending on whether the member chose a target leg count.

## Goals and non-goals

**Why now:** Every new market or surface that reads the pick board copies the same five-step pipeline and misses the
week cache. Consolidating board loading behind the board module after the unified market catalog lands keeps all
surfaces fast, consistent, and easy to extend.

**Goals:**

- Move the odds-version-keyed week board cache out of the web layer and into a shared loader inside the board module so
  pick board, slip, research, player lines, and search autofill reuse the same cached base rows.
- Keep single-game views fast by preserving scoped single-game and two-team roster lookups inside the loader instead of
  forcing a full-week read.
- Own the cross-game slip-leg signal-loading rule inside the board loader so web handlers cannot accidentally drop
  other-game signals during fit ranking.
- Expose a single suggestions entry point in the board module that dispatches between highlight selection and multi-leg
  parlay optimization.
- Remove the duplicate five-step board assembly pipelines from the web handlers.

**Non-goals:**

- Changing pick board UX, routes, HTMX swap targets, or sportsbook line-pairing rules.
- Altering current-sync odds filtering or how odds are fetched and stored during background refreshes.
- Changing highlight ranking, construction linter rules, or parlay optimizer scoring.

## Decision

Move week board caching, scoped single-game detail assembly, and suggestion dispatch into a shared loader in the board
module so every web surface reads through one seam.

### Before

```mermaid
flowchart LR
  subgraph Web["Web Handlers (5 Duplicate Pipelines)"]
    Pick["Pick Board + Private Week Cache"]
    Slip["Slip View (Uncached)"]
    Research["Research Explore (Uncached)"]
    Player["Player Lines (Uncached)"]
    Games["Game Props (Scoped)"]
  end

  Pick --> Board["Shallow Board Builders + Split Highlights/Optimizer"]
  Slip --> Board
  Research --> Board
  Player --> Board
  Games --> Board
  Pick --> Store[("SQLite Store")]
  Slip --> Store
  Research --> Store
  Player --> Store
  Games --> Store
```

### After

```mermaid
flowchart LR
  subgraph Web["Thin Web Handlers"]
    Pick["Pick Board"]
    Slip["Slip View"]
    Research["Research Explore"]
    Player["Player Lines"]
    Games["Game Props"]
  end

  Pick --> Loader["Board Loader (Shared Week Cache + Scoped Game Reads)"]
  Slip --> Loader
  Research --> Loader
  Player --> Loader
  Games --> Loader
  Pick --> Suggest["Unified Suggestions Dispatch"]
  Slip --> Suggest
  Loader -->|"Week views (cached by odds version)"| Store[("SQLite Store")]
  Loader -->|"Single-game views (scoped game + 2-team roster)"| Store
```

Putting the loader in the board module beats sharing a helper inside the web package because board caching, viewer
isolation, signal attachment, and suggestion dispatch are domain read concerns that can be tested directly against the
board module without HTTP scaffolding. It also beats caching only raw database rows because dual-book pairing and roster
matching are the main CPU cost on every request.

An earlier decision (`deepen-pick-board`) rejected having the board module query storage directly because single-game
HTMX partials needed scoped single-game and two-team roster queries rather than full-week loads. Revisiting that one
alternative makes sense now because a loader with separate week-wide and single-game methods preserves those exact
scoped queries for single-game detail, line-swap, and game-props views while letting every week-wide surface share the
odds-version-keyed cache. We keep that earlier decision's current-sync odds filtering and dual-book pairing intact.

Complexity is `medium` because the change coordinates a new storage-backed loader seam, odds-version cache invalidation,
viewer-independent row isolation, and cross-game slip-leg signal invariants across the board and web packages. Risk is
`medium` because cache-key or mutation bugs would affect pick board, slip, research, and player views at once, though
unit, race, and handler integration tests exercise the core paths.
