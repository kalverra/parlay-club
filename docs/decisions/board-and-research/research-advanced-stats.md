---
id: adr-research-advanced-stats
title: Add Next Gen Stats and richer nflverse metrics to research
type: decision
summary: Enrich player and team research cards with already-downloaded nflverse metrics and free weekly AWS Next Gen Stats, presented as compact visual tiles, overlays, and one-tap glossary explainers.
area: board-and-research
touched:
    - cmd/server
    - internal/analyzer
    - internal/db
    - internal/db/migrations
    - internal/ingest/nflverse
    - internal/ingest/nflverse/testdata
    - internal/refresh
    - internal/research
    - internal/web
    - web/templates
related:
    - data-refresh
    - data-sources
    - docs-hub
    - routes
    - schema
closed: "2026-12-30"
builds_on:
    - adr-research-visual-redesign
---

# Add Next Gen Stats and richer nflverse metrics to research

## Context

After the research redesign puts the primary chart above the fold, friends checking a player prop or team line still
miss the "how" behind the box score:

- **Receivers look identical on raw yards.** A deep threat who lives on 40-yard bombs (high variance, wind-sensitive)
  reads the same as a short-area YAC receiver with a safer reception floor, even though our weekly `nflverse` download
  already includes air yards, yards after catch, and 20+/40+ yard explosive plays.
- **Pass rush, turnovers, and defensive props have blind spots.** Quarterback interception streaks do not show whether
  throws went into tight windows or outpaced expected interceptions; defensive props (sacks and tackles) have no snap
  share tile even though defensive snap percentages are already in our weekly snap-count file; and team matchup views
  show EPA without pace, pass rate, or pass-rush pressure.
- **Player style and matchup context are missing.** Casual fans intuitively understand Next Gen Stats like receiver
  separation, running back stacked-box rate, rush yards over expected, and quarterback time to throw—and `nflverse`
  publishes those weekly AWS tracking CSVs for free—yet none of them appear in research today.

## Goals and non-goals

**Why now:** The redesigned research layout creates compact, phone-first slots—Shape & Usage tiles, Game Log overlays,
bar-tap popovers, and the Team Matchup card—where one or two market-tailored metrics can explain *why* a line sits where
it does without adding walls of text or spending a single paid API credit.

**Goals:**

- **Unlock already-downloaded `nflverse` columns:** Store and surface air yards, yards after catch, explosive plays (20+
  and 40+ yards), sacks, QB hits, interceptions, expected interceptions, defensive snap share, and team pace / pass rate
  from the weekly files we already fetch.
- **Ingest free weekly AWS Next Gen Stats via `nflverse`:** Sync passing (`time to throw`, `aggressiveness`,
  `intended air yards`), rushing (`stacked box %`, `rush yards over expected`), and receiving (`separation`, `cushion`,
  `YAC over expected`) fail-soft alongside the existing weekly `nflverse` sync, spending zero paid odds credits.
- **Visual-first, market-tailored display:** Show only the 1–2 stats that matter for the active market in the Shape &
  Usage card, bar-tap popover, Game Log overlay toggles, and Team Matchup view—readable in five seconds on a 375px phone
  screen.
- **Plain-English explainers for every new term:** Pair every new stat label with a one-tap glossary explainer so a
  friend who hates math knows what it means immediately.
- **Philosophy alignment:** Frame every metric neutrally to explain risk and style—never claiming an edge over Vegas,
  never altering Hit chance, Price tag, or Parlay grade, and keeping every pick allowed.

**Non-goals:**

- **Paywalled or proprietary models:** No scraping or integration with paid projection models (such as Silver Bulletin's
  ELWAY/QBERT, DVOA, or PFF grades).
- **Raw play-by-play or play-level charting:** Keep weekly aggregated CSVs only; skip multi-megabyte play-by-play and
  play-level charting files to protect single-instance SQLite size and sync speed.
- **Analyzer or grading changes:** New metrics inform research visuals only and do not feed into Hit chance, Price tag,
  Parlay grade, or construction linter rules.
- **Paid odds calls or new scheduled jobs:** Reuse the existing free weekly `nflverse` bulk refresh lane with no extra
  Cloud Tasks schedules.

## Decision

Extend the existing weekly `nflverse` sync to parse the unused high-signal columns already in our team, player, snap,
and expected-opportunity CSVs plus the three free weekly Next Gen Stats CSVs (`passing`, `rushing`, `receiving`), store
them in SQLite, and surface market-scoped visual tiles, chart overlays, and team pace/pass-rush bars in the redesigned
research surfaces with one-tap glossary explainers.

### Before

```mermaid
flowchart LR
  NV["nflverse weekly sync<br/>(EPA, shares, off snaps, exp opp)"] --> DB[("SQLite")]
  DB --> PRES["Player Research<br/>(Box logs, basic shares, EPA)"]
  DB --> TRES["Team Research<br/>(H2H EPA + L5 margins/totals)"]
```

### After

```mermaid
flowchart LR
  NV["nflverse weekly sync<br/>(+ air yds, YAC, explosives, def snaps,<br/>sacks, QB hits, pace, exp INTs)"] --> DB[("SQLite")]
  NGS["nflverse NGS [new, fail-soft]<br/>(separation, stacked box, RYOE,<br/>time to throw, tight-window %)"] --> DB
  DB --> PRES["Player Research<br/>(+ market-tailored NGS/usage tiles,<br/>air-yard overlays, bar-tap details)"]
  DB --> TRES["Team Research<br/>(+ pace/pass-rate & pass-rush bars)"]
  GLOSS["In-app Glossary [new terms]"] --> PRES
  GLOSS --> TRES
```

**Why this beats the alternatives:**

- **Weekly `nflverse` + NGS CSVs over paywalled models or raw play-by-play:** Keeps zero external API cost, avoids ToS
  scraping risk, stays small in SQLite, and fits our existing pure-Go CSV ingest and fail-soft sync pattern.
- **Market-scoped tiles and popovers over a full stats table:** Preserves the five-second phone read by showing only the
  1–2 stats relevant to the bet someone tapped (for example, separation and air yards on receiving props; stacked box %
  and RYOE on rushing props).
- **Neutral research context over analyzer grade inputs:** Sportsbooks already price tracking stats into closing lines,
  so showing them as plain-English context helps friends understand variance and style without pretending to beat Vegas.

**Ratings:**

- **Complexity is `medium`** because the change coordinates new CSV ingest, SQLite schema additions, weekly sync
  merging, market-scoped research shaping, template visuals, and glossary entries across several packages while keeping
  fail-soft behavior when NGS rows are absent.
- **Risk is `medium`** because it adds additive SQLite columns, parses three external CSV feeds whose headers or empty
  cells can vary, and introduces new mobile UI tiles and overlays whose visual layout is only partially exercised by Go
  unit and template tests.

## Overview

### Before

```mermaid
flowchart LR
  NV["nflverse weekly sync<br/>(EPA, shares, off snaps, exp opp)"] --> DB[("SQLite")]
  DB --> PRES["Player Research<br/>(box logs, basic shares, EPA)"]
  DB --> TRES["Team Research<br/>(H2H EPA + L5 margins/totals)"]
```

### After

```mermaid
flowchart LR
  NV["nflverse weekly sync<br/>(+ air yds, YAC, explosives, def snaps,<br/>sacks, QB hits, pace, exp INTs)"] --> SYNC["refresh.syncNFLverse"]
  OPP["ep_weekly [fail-soft]<br/>(+ expected interceptions)"] --> SYNC
  NGS["nflverse NGS [new, fail-soft]<br/>(time to throw, tight-window %,<br/>separation, stacked box, RYOE)"] --> SYNC
  SYNC --> DB[("nflverse_player_weeks<br/>(+ nullable NGS columns)<br/>nflverse_team_weeks (+ pass rush)")]
  DB --> PRES["Player Research<br/>(market-scoped usage tiles,<br/>Air Yards / Def Snap % overlays,<br/>bar-tap details)"]
  DB --> TRES["Team Research<br/>(+ Pace & Pass Rate,<br/>Pass Rush vs. Protection)"]
  GLOSS["In-app Glossary [new terms]"] --> PRES
  GLOSS --> TRES
```

## Consequences

- Easier: research pages now explain player style and team pressure with free weekly `nflverse` data, showing only the
  market-relevant tiles and overlays.
- Easier: weekly sync degrades cleanly when optional feeds fail—stored expected-opportunity and NGS columns are
  preserved instead of zeroed—and missing NGS rows render as `—`, not `0.0`.
- Easier: every new tile and team style label links to a plain-English glossary popover, with neutral copy and no change
  to Hit chance, Price tag, or Parlay grade.
- Harder: the schema and weekly sync now cover many optional columns and three upstream NGS CSVs whose headers and
  volume thresholds can change, so failures must stay per-feed and nullable.
- Harder: glossary slugs, route reference lists, and tile emission need to stay in step as new terms are added (see
  Follow-ups).
- Revisit: whether `Exp INTs` should gain a dedicated glossary slug and popover; its tile currently ships without a
  `term-tip`.
- Revisit: whether the defensive box stats parsed by ingest (`DefSacks`, `DefQBHits`, `DefTacklesSolo`,
  `DefTackleAssists`) should be persisted if defense research expands.

## Alternatives considered

- **Paywalled models (ELWAY/QBERT, DVOA, PFF) or raw play-by-play:** rejected to keep zero external API cost, avoid
  scraping risk, protect single-instance SQLite size, and stay within pure-Go CSV ingest.
- **Non-null defaults for NGS columns:** rejected in favor of nullable `REAL` columns so low-volume players and missing
  weeks stay absent and do not drag averages toward zero; real zero weeks still count.
- **A full advanced-stats table:** rejected in favor of market-scoped tiles and bar-tap details to preserve the
  five-second phone read.
- **Feeding new stats into analyzer grades:** rejected because sportsbooks already price tracking data, and the product
  promise keeps research neutral and grade math untouched.
- **Loading team style for every research request:** rejected; `IncludeStyleMatchup` gates the query to the full bet
  research page so pick-time and slip-leg previews skip it.
- **Overwriting stored expected-opportunity / NGS columns on a failed feed:** rejected; the sync preserves existing
  columns and tests recovery and later failures.

## Implementation notes

- The plan's tile cap forces a priority order: advanced tiles fill the four-slot card before base position tiles, and
  receiving or rushing markets drop lower-priority tiles at the cap.
- NGS rows only decorate existing player-week rows. Unmatched GSIS IDs, `week <= 0` aggregates, and other seasons are
  skipped; without a matching player week, the NGS values are not stored.
- Team style rows are gated per team and metric: a side without data shows `—` with no rank or bar, missing teams are
  excluded from league ranks, and a row disappears when neither team has the metric (including Week 1, where no prior
  team weeks exist).
- Team style rows read the freshness-gated `TeamDefenseProfile`, so league ranks and the EPA block share one owner, and
  clean games count in the sack and pass-rush averages.
- Defensive box stats are parsed during ingest but not stored in migration 0051, matching the design's additive column
  list; this is intentional, not a sync failure.
- `Exp INTs` uses an empty `TermSlug` because the glossary has no dedicated entry for it; `Def Snap %` points at the
  dedicated `def-snap-share` entry rather than the offensive `snap-share` term.

## Follow-ups

- Fix `docs/reference/routes.md:544`: the `/build/bet` market-scoped tile list omits Time to Throw, Tight-Window %, and
  Exp INTs, all of which `buildMarketUsageTiles` still emits for passing markets (`Exp INTs` on `PASS_INT`). Add those
  three terms to the parenthetical so the route reference matches the tiles and the docs hub's inline term list.
- Add a `def-snap-share`-style dedicated glossary entry and `TermSlug` for `Exp INTs` so its passing-market tile gets a
  one-tap `term-tip` explainer like the other advanced tiles.
