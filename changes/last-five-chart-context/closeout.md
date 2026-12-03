# Close-out

## Overview

```mermaid
flowchart LR
  LOG["Game log & opp defense stats"] --> BAR["Last-5 chart bar"]
  RANKS["Defense rank badges"] --> BAR
  DB["Local SQLite games & odds (batch lookup)"] -->|"Weather & home-book or median line"| BAR
  BAR --> UI["Stat, OVER/UNDER vs today's line, opponent, badges, weather & past line"]
```

## Consequences

- **Easier:** Reading why a past game spiked or dipped on both the player last-5 chart and the opposing-defense last-5 chart, at phone width, with zero paid API calls.
- **Easier:** Reusing batch SQLite game and odds lookups and shared row scanners across other views that need multi-game context.
- **Harder:** Keeping five chart columns readable on a `375px` phone screen with two extra footer lines; relies on `text-[9px]` truncated text.
- **Revisit:** Coverage for historical lines stops at what was synced into `odds`; if older or un-synced weeks need lines later, consider reading archived `api_bodies` or adding a separate backfill.

## Alternatives considered

- **Separate game-by-game table below the chart:** Rejected because it separates weather and past lines from the bars they explain on narrow phone screens.
- **Parsing raw `api_bodies` blobs at render time:** Rejected in favor of batch-querying `games` and `odds` in SQLite to keep research page loads fast.
- **Fetching missing history from external APIs on render:** Rejected to preserve scarce Odds API and Parlay API credits; missing weather or lines are omitted instead.

## Implementation notes

- The plan shipped without deviations: player charts resolve games by ESPN event ID or nflverse week fallback, and opposing-defense charts resolve games by week and team pair.
- Past games missing from `games`, missing weather fields, or missing matching `odds` rows omit weather or the historical line rather than rendering placeholders.
- Historical line lookup prefers the viewer's home book, falls back to the cross-book median, and uses `player_matches` aliases when sportsbook player names differ from ESPN or nflverse names.

## Follow-ups

None.
