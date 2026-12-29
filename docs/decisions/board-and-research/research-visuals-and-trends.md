---
id: adr-research-visuals-and-trends
title: Visual research page with historical lines and correlated trends
type: decision
summary: Upgrade the Research page to favor visuals over text, preserve historical closing lines so players can see how often a player beat their actual game lines, and display game-by-game correlated volume trends under the chart.
area: board-and-research
touched:
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/oddsync
    - internal/refresh
    - internal/research
    - internal/sandbox
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - routes
    - sandbox-replay
    - schema
    - slips
closed: "2026-12-29"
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

## Overview

### Before

```mermaid
flowchart LR
  PRUNE["PruneSettledWeeks<br/>(deletes all prior odds)"] -.->|"no lines left"| CHART["Fixed L5 player chart<br/>(today's line only)"]
  NFLV["nflverse_player_weeks"] --> TILES["10 static text/number tiles<br/>+ tall Why-this-line table"]
  NFLV --> L3["4 static L3 usage averages"]
```

### After

```mermaid
flowchart LR
  ODDS[("odds")] -->|"PruneSettledWeeks snapshots primary lines first"| HL[("historical_lines<br/>(1 compact closing line per game/market/subject)")]
  ARCH[("api_responses odds:*")] -.->|"one-time marker-gated backfill"| HL
  HL --> CHART["L5 / L10 / Season chart<br/>(per-bar line tick + Beat own line X/N)"]
  LOG[("player_gamelogs")] --> CHART
  NFLV[("nflverse_player_weeks")] --> CORR["Market-mapped correlated rows<br/>(aligned under bars + trend arrow)"]
  NFLV --> VIS["Visual summary<br/>(hit dots, range bullet, 1-32 EPA bars, expected vs actual)"]
  CHART --> PAGE["Research & bet pages"]
  CORR --> PAGE
  VIS --> PAGE
```

## Consequences

- **Easier:** A player's past games keep a compact primary closing line after settled-week pruning, so charts can show
  each game's line and a "Beat own line" count instead of only this week's line.
- **Easier:** The closing-line rule lives in one exported fold (`db.HistoricalQuote` and `db.FoldHistoricalLines`), used
  by both the prune snapshot and the archive backfill, so the two paths cannot drift.
- **Easier:** Research reads like a phone-first page: hit-dot strip, range bullet, 1–32 EPA spectrum bars, correlated
  volume rows under the chart, and a collapsed "Why this line is here" breakdown.
- **Easier:** Players can widen the chart to L10 or the full season without changing the L5 and season summary stats.
- **Harder:** `PruneSettledWeeks` now owns a second table write inside its transaction, and `historical_lines` becomes
  durable state that schema, refresh, replay, and sandbox reset docs must keep in step.
- **Harder:** Correlated trend arrows depend on formatted display precision, so any change to a metric's formatter or
  trend threshold must keep arrow direction consistent with the rendered delta.
- **Revisit:** Historical matching relies on normalized player names plus team and existing `player_matches` aliases;
  archived props may carry an empty team and unmatched archive names still miss their line.
- **Revisit:** The standalone player sheet still shows the old static `UsageTiles` below the new visual summary even
  though correlated rows now carry the game-by-game usage detail.

## Alternatives considered

- **Keep raw odds rows forever instead of pruning.** Rejected because multi-book alternate lines and sportsbook deep
  links bloat SQLite and Litestream replication. One primary closing line per game/market/subject is far smaller and
  keeps the chart lookup fast.
- **Add a client-side charting library.** Rejected to keep the PWA server-rendered, lightweight, and fast at phone
  width; the visuals are plain HTML/CSS.
- **Show a trend arrow on any non-zero recent-vs-season move.** Replaced with a 2% relative threshold plus a 0.001 floor,
  and arrows are suppressed when the formatted delta displays as zero, so rounding noise does not read as a trend.
- **Gate the archive backfill on `historical_lines` being empty.** Rejected after a snapshot row from the current prune
  pass blocked recovery of older settled weeks. The persisted `historical_lines:backfill` marker plus a per-game skip
  now allows a one-time rescan while staying idempotent.
- **Keep separate closing-line folds in `internal/db` and `internal/oddsync`.** Rejected in the final fix; both paths
  now call the one exported fold.
- **Invent an Off Overall EPA rank for the spectrum.** Rejected because the analyzer exposes only Off pass, Off rush,
  Def pass, Def rush, and Def overall; the spectrum renders those five ranks.

## Implementation notes

- `historical_lines` is migration `0048_historical_lines.sql`. `Store.PruneSettledWeeks` snapshots primary
  (`is_alt = 0`, non-null `line`) closing lines before deleting raw settled `odds`, keeping the newest quote per book
  and side, DK/FD lines, and a consensus line (DK/FD average, else median).
- Chart lookup prefers raw `odds` and falls back to `historical_lines` for settled games, honoring the viewer's home
  book (`dk_line` / `fd_line`) and falling back to consensus. Per-bar ticks share the chart's Y-axis scale.
- The archive backfill runs off the prune pass, once per database, gated by the persisted
  `historical_lines:backfill` sync_state marker; clearing that row re-arms the scan. Backfilled prop rows may carry an
  empty team and are matched by normalized player name; an archive name with no matching alias will not resolve.
- Summary stats (`L5Median`, `L5Min`, `L5Max`, `L5Hits`, `SeasonHits`) stay L5/season-scoped regardless of the chart
  window. `OwnLineHits`/`OwnLineTotal` and correlated values follow the rendered window bars, while recent-3/season
  averages and the expected-vs-actual callout stay season/L5-scoped.
- The expected-vs-actual callout emits only when the mapped market has non-zero expected stats and an L5 gap of at least
  10%, and renders only on `/research/bet`, not the standalone player sheet.
- Window toggle links always target `/research/players/{id}` (preserving market and comparison line), so on
  `/research/bet` they swap the player partial without keeping the bet page URL.
- Unsupported markets such as kicking omit correlated rows rather than inventing metrics. Long windows (L10/Season)
  scroll horizontally with a fixed minimum column width; L5 fits phone width.
- `docs/reference/schema.md` needed its front-matter line budget raised from 750 to 800 for the new table and
  conventions.

## Follow-ups

- Render the expected-vs-actual callout on the standalone player research sheet (`research-player` partial), not only
  on `/research/bet`, with view mapping, handler/template coverage, and a route doc update.
- Make the L5/L10/Season toggle preserve the `/research/bet` URL and reload context when used on the bet page (or add
  bet-specific window links), instead of swapping to `/research/players/{id}`.
- Carry the active `window` parameter through Research Explorer chip and search URLs so moving between explorer entries
  keeps L10 or Season selected.
- Retire or slim the static position-tailored `UsageTiles` now that correlated trend rows show game-by-game usage, so
  the player sheet does not repeat the same information below the visual summary.
- Resolve historical lines for archive odds names that lack a `player_matches` alias, or surface a diagnostic when
  matching falls back to name only.
- Keep the backfill comment in `internal/refresh/prune.go` explicit that the scan runs once per database until the
  persisted `historical_lines:backfill` sync_state row is cleared (the final fix already reworded it; this records the
  rule for future edits).
