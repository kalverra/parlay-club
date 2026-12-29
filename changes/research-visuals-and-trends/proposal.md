---
slug: research-visuals-and-trends
status: implementing
created: "2026-12-29"
summary: Upgrade the Research page to favor visuals over text, preserve historical closing lines so players can see how often a player beat their actual game lines, and display game-by-game correlated volume trends under the chart.
accepted_by:
    - adam
accepted_at: "2026-12-29T16:07:03Z"
area: board-and-research
complexity: medium
risk: medium
---

# Visual research page with historical lines and correlated trends

## Context

The Research page today carries a lot of good cached data, but presents too much of it as walls of numbers and text. A
player sheet shows ten identical numeric stat boxes plus a multi-row "Why this line is here" text table before you even
reach the chart.

Two deeper data gaps also weaken the read:

1. **Missing historical lines:** The player Last-5 bar chart already has a slot for each past game's betting line, but
   weekly pruning deletes all raw odds rows for settled weeks. As a result, past games only compare against
   *this week's* line—players cannot tell whether someone consistently beat their actual lines (books underpricing them)
   or whether this week's line simply moved up.
2. **Static usage averages instead of trends:** Weekly nflverse data (snap count, snap %, targets, target share,
   carries, carry share, pass attempts, red-zone opportunities, CPOE, and expected yards/TDs) is already cached in
   SQLite, yet the page collapses it into four static 3-game averages. When a receiver had a 28-yard dud three weeks
   ago, you cannot tell from the chart whether they ran fewer snaps or just had bad luck on 9 targets.

## Goals and non-goals

**Why now:** Every underlying data feed (ESPN game logs, Parlay/Odds API lines, and nflverse weekly player/opportunity
stats) is already ingested and cached. Fixing the pruning loss and surfacing trends visually requires zero new external
APIs or paid credits.

**Goals:**

- Preserve a compact snapshot of primary closing lines before settled-week pruning deletes raw odds rows (and backfill
  from the existing API response archive where available).
- Render each past game's historical closing line directly on the player bar chart (as a per-bar marker alongside this
  week's target line) and show a **"Beat own line"** hit count (e.g., `4/5`).
- Surface market-relevant correlated stats (e.g., Snap % + Targets + Target Share for receiving; Snap % + Carries +
  Carry Share for rushing; Pass Attempts + CPOE for passing; Red-Zone Opps + Snap % for TDs) aligned
  **game-by-game directly beneath the chart bars**, with a trend arrow comparing recent volume to the season baseline.
- Shift the Research page from text/number grids to compact visuals: an L5 hit-dot strip, a min/max/median range bullet
  bar showing where today's line sits, a 1–32 spectrum bar for opponent offense/defense EPA ranks, an actual-vs-expected
  (`ff_opportunity`) callout when available, and a collapsed-by-default breakdown under a one-line "Why this line is
  here" headline.
- Add an **L5 / L10 / Season** window toggle on the player chart using the full cached game log.

**Non-goals:**

- Keeping full raw multi-book alternate lines and deep links in SQLite forever (we only keep one compact primary
  closing-line snapshot per settled game/market/subject).
- Adding LLM-generated prose summaries or external paid stat feeds.
- Redesigning the Tier 1 Research Explorer table filters or Pick Board layouts.

## Decision

### Before

```mermaid
flowchart LR
  PRUNE["PruneSettledWeeks<br/>(deletes all prior odds)"]
  CHART["Player L5 chart<br/>(today's line only)"]
  PRUNE -.->|"no lines left"| CHART
  NFLV["nflverse_player_weeks<br/>(snaps, targets, carries, exp)"]
  TILES["10 static text/number tiles<br/>+ tall Why-this-line table"]
  NFLV --> TILES
```

### After

```mermaid
flowchart LR
  PRUNE["PruneSettledWeeks<br/>(snapshots primary lines first)"]
  HLINES["historical_lines<br/>(compact closing line per game)"]
  PRUNE --> HLINES
  HLINES --> CHART["L5 / L10 / Season chart<br/>(per-bar line + Beat own line)"]
  NFLV["nflverse_player_weeks<br/>(snaps, attempts, shares, exp)"]
  CORR["Aligned correlated trend rows<br/>(game-by-game + trend arrow)"]
  NFLV --> CORR
  NFLV --> VIS["Compact visual summary<br/>(hit dots, bullet, 1-32 EPA, exp vs actual)"]
```

We will snapshot primary closing lines into a small dedicated table right before settled-week pruning runs, map each
player market to its highest-signal correlated volume metrics from `nflverse_player_weeks`, and replace the dense
stat-tile wall on the Research sheet with phone-first visual primitives rendered in plain HTML/CSS/SVG.

Stopping `PruneSettledWeeks` from deleting old `odds` rows was rejected because raw multi-book alternate lines and
sportsbook deep links bloat SQLite and Litestream replication unnecessarily; a single primary closing-line row per
game/market/subject is an order of magnitude smaller and fast to query. Adding a heavy client-side charting library was
rejected to keep the PWA lightweight, server-rendered, and fast on phones.

`complexity` is `medium` because the change spans SQLite schema and pruning/backfill logic, `internal/research` data
assembly for historical lines and market-mapped correlated stats, and phone-first visual templates across both player
and bet research pages. `risk` is `medium` because modifying `PruneSettledWeeks` touches persistent SQLite state and
chart layout changes must degrade cleanly when historical lines or nflverse rows are missing.
