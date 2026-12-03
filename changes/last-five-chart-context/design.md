# Design: Show game weather and historical line on last-5 charts

## Context

`internal/web/research.go` builds two last-5 bar charts for `PlayerResearchView`, rendered in
`web/templates/partials.html`:

1. **Player Last-5 chart (`PlayerChart`):** `buildPlayerChart` consumes `[]float64` values and `[]espn.GameLogEntry`
   (which carry `EventID`, `Week`, `Opponent`, `AtVs`).
2. **Opposing Defense Last-5 chart (`OppDefenseChart`):** `buildOppDefenseChart` consumes `[]analyzer.OppDefenseGame`
   (which carry `SeasonType`, `WeekNum`, `PlayerName`, `Team`, `Value`).

Both charts populate `[]HitBarView` and pass it to `buildBarChart`. Today `HitBarView` only carries `Label`, `SubLabel`,
`Value`, `ValueStr`, `OpponentLabel`, `OverallDef`, and `PosDef`. Meanwhile, SQLite already stores per-game weather on
`games` (`indoor`, `temp_f`, `wind_mph`, `wind_gust_mph`, `precip_in`) and historical odds rows on `odds` keyed by
`(game_id, book, market_type, team, player_name, side)`. `formatGameWeather(db.Game)` already formats compact weather
strings such as `"Indoor"` or `"48°F · 18 mph"`.

```mermaid
flowchart LR
  LOG["espn.GameLogEntry (EventID)"] --> BAR["HitBarView"]
  OPP["analyzer.OppDefenseGame (WeekNum, Team)"] --> BAR
  GAMES["db.Game (weather)"] -.->|"not joined today"| BAR
  ODDS["db.Odds (historical line)"] -.->|"not joined today"| BAR
```

## Approach

Enrich `HitBarView` with optional `Weather` and `LineStr` (for example `"O/U 245.5"` or `"245.5"`) fields, populated
from local SQLite `games` and `odds` records without making any external API calls.

### Resolving weather and historical line per bar

```mermaid
flowchart TD
  ENTRY["Past game (EventID or Week+Team+Opp)"] --> GAME["Lookup db.Game"]
  GAME -->|"found"| WX["formatGameWeather(game)"]
  GAME -->|"missing"| NOWX["Omit weather"]
  GAME -->|"found game_id"| ODDS["Lookup archived/stored odds for game_id + market + player"]
  ODDS -->|"found line"| LINE["Format historical line"]
  ODDS -->|"missing"| NOLINE["Omit line"]
```

- **Player Last-5 chart:** Each `espn.GameLogEntry` carries `EventID`, which matches `games.id`. Batch-load those games
  by ID for weather (`formatGameWeather`) and query stored `odds` for `(game_id, market_type, player_name/player_id)`
  using the home book / median line convention already used by the board.
- **Opposing Defense Last-5 chart:** `OppDefenseGame` has `SeasonType`, `WeekNum`, and `Team` (the opposing player's
  team) alongside the defense team. Resolve the matching `db.Game` for that week and team pair to obtain `game_id`,
  weather, and the stored `odds` line for that player and market.
- **Fallback behavior:** When a past game is not in `games`, has no weather fields populated, or has no stored `odds`
  line for that player/market, leave `Weather` or `LineStr` empty and omit it from the bar footer so older weeks never
  show broken placeholders.
- **Target-line comparison unchanged:** Today's `comparisonLine` (`Target: ...` dashed line and `OVER`/`UNDER` coloring)
  remains the reference for bar height and color; the past game's own line is displayed as context metadata beneath the
  bar (e.g., `Line 241.5`).

### Phone-width template layout

In `web/templates/partials.html` (both `PlayerChart` and `OppDefenseChart`), render `Weather` and `LineStr` as compact
`text-[9px]`/`text-[10px]` muted lines in the bar footer below the opponent/week and defense rank badges, using
`truncate` and `max-w-full` so 5 bars fit cleanly at `375px` width without horizontal scrolling.

### Trade-offs

- Reading from `games` and `odds` in SQLite keeps render latency fast and avoids parsing raw `api_bodies` blobs on every
  research page load. If a past game was never synced into `odds` (for example, pre-archive weeks), the line is simply
  omitted rather than triggering an external fetch.

## Verification

- Automated tests: `go generate ./...`, `golangci-lint run ./...`, and `go test ./...` (including `internal/web` tests
  with seeded past `games` weather and `odds` rows verifying both `PlayerChart` and `OppDefenseChart` populate `Weather`
  and `LineStr`, and omit them cleanly when absent).
- Behavioral checks:
  - Player Last-5 bars display `"Indoor"` or `"48°F · 18 mph"` and `"Line 241.5"` when present in SQLite.
  - Opposing Defense Last-5 bars resolve the matching week/team game and display its weather and line when present.
  - Bars with missing weather or missing historical odds render cleanly at `375px` phone width with no empty badges.

## Risks

- **Sparse historical `odds` coverage:** Weeks where props were not synced for a past player will have no `odds` row, so
  `LineStr` is omitted for those bars; this is expected and non-fatal.
- **Name matching on `odds`:** Sportsbook `player_name` strings in `odds` may differ slightly from ESPN/nflverse names;
  use canonical player ID / normalized name matching already present in `internal/db` to maximize hit rate.
- **Vertical density on phone screens:** Adding two small metadata lines under 5 narrow columns could wrap awkwardly if
  weather text is long; keep `formatGameWeather` concise (`Temp · Wind` or `Indoor`) with `truncate`.

## TODO

### Phase 1: Resolve and render past game weather and line on last-5 charts

Complexity: medium (joins `espn.GameLogEntry` and `analyzer.OppDefenseGame` with SQLite `games` and `odds` using
canonical player/game matching while handling missing history cleanly)

Risk: medium (historical `odds` coverage varies across weeks and phone-width bar footers rely on template inspection
alongside unit tests)

- [x] Add `Weather` and `LineStr` to `HitBarView` in `internal/web/research.go`, add a batch lookup helper in
  `internal/db` / `internal/web/research.go` to resolve past `db.Game` weather and stored `odds` lines for both
  `buildPlayerChart` and `buildOppDefenseChart`, and add unit tests covering present and missing history.
- [x] Render `Weather` and `LineStr` compactly in the `PlayerChart` and `OppDefenseChart` bar footers in
  `web/templates/partials.html`, and update `docs/` board-and-research documentation for the enriched chart context.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
