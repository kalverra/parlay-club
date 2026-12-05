---
id: adr-last-five-chart-context
title: Show game weather and historical line on last-5 charts
type: decision
summary: Enrich each bar in the last-5 charts with the past game's stored weather summary and recorded historical line from local game and archive records, leaving today's target-line comparison unchanged.
area: board-and-research
touched:
    - internal/db
    - internal/web
    - web/templates
related:
    - routes
    - slips
closed: "2026-12-03"
---

# Show game weather and historical line on last-5 charts

## Context

On the player research view, the "Last 5 Games" player chart and the opposing-defense "Last 5 vs Position" chart show
each past game's stat total against today's target line, along with opponent/player, week, and defense rank badges. They
do not show the weather of each past game (such as indoor/dome or wind and temperature) or what the betting line was for
that game. Without that context, a sharp dip or spike in the last five bars looks like pure form variance even when it
happened in high wind or against a very different line.

## Goals and non-goals

Goals:

- Show each past game's weather summary and recorded betting line on the last-5 charts using already-stored game,
  weather, and archived odds/prop data.
- Keep phone-width bars readable and omit weather or historical line cleanly when local history does not have them.
- Spend zero extra paid API credits when rendering charts.

Non-goals:

- Fetching or backfilling missing historical weather or odds from external paid APIs at render time.
- Changing how today's target line or OVER/UNDER bar coloring is calculated.

## Decision

Enrich each bar in the last-5 charts with the past game's stored weather summary and recorded historical line from local
game and archive records, leaving today's target-line comparison unchanged.

### Before

```mermaid
flowchart LR
  LOG["Game log & opp defense stats"] --> BAR["Last-5 chart bar"]
  RANKS["Defense rank badges"] --> BAR
  BAR --> UI["Stat, OVER/UNDER vs today's line, opponent, badges"]
```

### After

```mermaid
flowchart LR
  LOG["Game log & opp defense stats"] --> BAR["Last-5 chart bar"]
  RANKS["Defense rank badges"] --> BAR
  HIST["Stored game weather & archived line (new)"] --> BAR
  BAR --> UI["Stat, OVER/UNDER, opponent, badges, weather & past line"]
```

Attaching weather and the past line directly to each bar beats adding a separate game-by-game table below the chart
because it keeps the conditions paired with the bar at a glance on narrow phone screens.

- **Complexity (`medium`):** Resolving each past game's weather and recorded line requires joining game-log entries with
  stored game records and archived odds/props while handling missing history cleanly.
- **Risk (`medium`):** Past-game archive coverage can vary across older weeks, and fitting two extra metadata lines per
  bar at phone width relies on visual verification alongside unit tests.

## Overview

```mermaid
flowchart LR
  LOG["Game log & opp defense stats"] --> BAR["Last-5 chart bar"]
  RANKS["Defense rank badges"] --> BAR
  DB["Local SQLite games & odds (batch lookup)"] -->|"Weather & home-book or median line"| BAR
  BAR --> UI["Stat, OVER/UNDER vs today's line, opponent, badges, weather & past line"]
```

## Consequences

- **Easier:** Reading why a past game spiked or dipped on both the player last-5 chart and the opposing-defense last-5
  chart, at phone width, with zero paid API calls.
- **Easier:** Reusing batch SQLite game and odds lookups and shared row scanners across other views that need multi-game
  context.
- **Harder:** Keeping five chart columns readable on a `375px` phone screen with two extra footer lines; relies on
  `text-[9px]` truncated text.
- **Revisit:** Coverage for historical lines stops at what was synced into `odds`; if older or un-synced weeks need
  lines later, consider reading archived `api_bodies` or adding a separate backfill.

## Alternatives considered

- **Separate game-by-game table below the chart:** Rejected because it separates weather and past lines from the bars
  they explain on narrow phone screens.
- **Parsing raw `api_bodies` blobs at render time:** Rejected in favor of batch-querying `games` and `odds` in SQLite to
  keep research page loads fast.
- **Fetching missing history from external APIs on render:** Rejected to preserve scarce Odds API and Parlay API
  credits; missing weather or lines are omitted instead.

## Implementation notes

- The plan shipped without deviations: player charts resolve games by ESPN event ID or nflverse week fallback, and
  opposing-defense charts resolve games by week and team pair.
- Past games missing from `games`, missing weather fields, or missing matching `odds` rows omit weather or the
  historical line rather than rendering placeholders.
- Historical line lookup prefers the viewer's home book, falls back to the cross-book median, and uses `player_matches`
  aliases when sportsbook player names differ from ESPN or nflverse names.

## Follow-ups

None.
