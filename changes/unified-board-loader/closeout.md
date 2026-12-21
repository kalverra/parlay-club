# Close-out

## Overview

`internal/board` now owns the `OddsVersion`-keyed week board cache (`Loader.LoadWeek`), scoped single-game board loading (`Loader.LoadGame`), cross-game slip-leg signal collection, and unified suggestion dispatch (`Suggestions`). All six web surfaces—pick board, slip view, research explore, bet research, game props, player lines, and search autofill—route through that seam.

### Before

```mermaid
flowchart LR
  subgraph Web["Web Handlers (Duplicate Pipelines)"]
    Pick["Pick Board + Private Week Cache"]
    Slip["Slip View (Uncached)"]
    Research["Research Explore (Uncached)"]
    Player["Player Lines (Uncached + Alts)"]
    Suggest["Search Autofill (Uncached)"]
    Games["Game Props + Bet Research (Scoped)"]
  end

  Pick --> Board["Pure Board Builders + Split Highlights/Optimizer"]
  Slip --> Board
  Research --> Board
  Player --> Board
  Suggest --> Board
  Games --> Board
  Pick --> Store[("SQLite Store")]
  Slip --> Store
  Research --> Store
  Player --> Store
  Suggest --> Store
  Games --> Store
```

### After

```mermaid
flowchart LR
  subgraph Web["Thin Web Handlers + research.Service"]
    Pick["Pick Board"]
    Slip["Slip View"]
    Research["Research Explore & Bet"]
    Player["Player Lines"]
    Suggest["Search Autofill"]
    Games["Game Props"]
  end

  Pick --> Loader["board.Loader (Week Cache + Scoped Game Reads)"]
  Slip --> Loader
  Research --> Loader
  Player --> Loader
  Suggest --> Loader
  Games --> Loader
  Pick --> Dispatch["board.Suggestions"]
  Slip --> Dispatch
  Loader -->|"LoadWeek (keyed by week, book, alts, OddsVersion)"| Store[("SQLite Store")]
  Loader -->|"LoadGame (single game + 2-team roster)"| Store
```

## Consequences

- **Easier:** New board-backed surfaces reuse one `OddsVersion`-invalidated cache and one suggestion dispatch without copying storage, dual-book pairing, or signal-loading glue.
- **Easier:** Single-game HTMX latency stays bounded because `LoadGame` reads only one game's odds and a two-team roster without warming the week cache.
- **Easier:** Board caching, viewer isolation, and cross-game slip-leg signal scoping are testable directly in `internal/board` without HTTP scaffolding.
- **Harder:** Callers with a subset of games must pass `AllGames` alongside `Games` to `LoadWeek` so a scoped slice never poisons the week cache.
- **Harder:** Callers must treat `Row` pointer fields returned by `LoadWeek` as read-only to avoid mutating the shared cached backing slice across concurrent viewers.
- **Revisit:** If another surface needs to share the single-game read or if `pickDetailData` grows slower on closed games, gate `LoadGame`'s signal loading behind the game-open check.

## Alternatives considered

- **Shared helper inside `internal/web`:** Rejected because board caching, viewer isolation, signal attachment, and suggestion dispatch are domain read concerns that belong in `internal/board` where they can be tested without HTTP handlers.
- **Single `Load` method that always warms the week cache:** Rejected because single-game HTMX endpoints (game detail, line swap, game props, bet research) should not trigger a full-week odds and roster read on a cold cache.
- **Caching raw `[]db.Odds` instead of built `[]board.Row`:** Rejected because dual-book pairing and roster matching dominate per-request CPU; caching viewer-independent base rows avoids rebuilding them on every hit.
- **Replacing the `deepen-pick-board` ADR:** Rejected because current-sync odds filtering, dual-book pairing, slate building, and leg grouping remain unchanged; only its objection to storage-backed loading inside `internal/board` was revisited via the `LoadWeek`/`LoadGame` split.

## Implementation notes

- Bet research (`Service.LoadBet`) and player lines (`Service.LoadPlayerLines`) had already moved out of `internal/web` into `internal/research`, so `research.Service` gained `WithBoard(*board.Loader)` and both `web.NewWithDeps` and the research handler fallback attach the shared loader.
- `slipBoardRows` and `slipSplitLinesForLegs` gained an `allWeekGames` parameter so callers that already loaded the week's games avoid an extra `GamesForWeek` query and never pass a subset as the cacheable week.
- `NewShareHandler` also initializes `publicDeps.Board` when nil to match `ReplayCache` and `Record` and prevent nil-pointer panics on shared-slip routes.
- `loadBoardSignalsForRows` remains in `internal/web/pick.go` because the `gameID != ""` highlights branch and `slipHighlights` still score already-loaded rows.
- `LoadGame` in `pickDetailData` loads analyzer signals when `WithSignals` is true before `board.Slates` checks whether the game is still open and in-window.
- `LoadWeek` rechecks `Store.OddsVersion()` before caching and guards writes with `existing.version >= version` so concurrent stale builds cannot overwrite newer odds.

## Follow-ups

- Move signal loading behind the game-open check in `pickDetailData` so closed or out-of-window games skip unused analyzer queries.
- Remove `loadBoardSignalsForRows` from `internal/web/pick.go` once the `gameID != ""` highlights branch and `slipHighlights` reuse loader-provided signals directly.
