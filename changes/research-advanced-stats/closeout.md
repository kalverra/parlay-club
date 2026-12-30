# Close-out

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

- Easier: research pages now explain player style and team pressure with free weekly `nflverse` data, showing only the market-relevant tiles and overlays.
- Easier: weekly sync degrades cleanly when optional feeds fail—stored expected-opportunity and NGS columns are preserved instead of zeroed—and missing NGS rows render as `—`, not `0.0`.
- Easier: every new tile and team style label links to a plain-English glossary popover, with neutral copy and no change to Hit chance, Price tag, or Parlay grade.
- Harder: the schema and weekly sync now cover many optional columns and three upstream NGS CSVs whose headers and volume thresholds can change, so failures must stay per-feed and nullable.
- Harder: glossary slugs, route reference lists, and tile emission need to stay in step as new terms are added (see Follow-ups).
- Revisit: whether `Exp INTs` should gain a dedicated glossary slug and popover; its tile currently ships without a `term-tip`.
- Revisit: whether the defensive box stats parsed by ingest (`DefSacks`, `DefQBHits`, `DefTacklesSolo`, `DefTackleAssists`) should be persisted if defense research expands.

## Alternatives considered

- **Paywalled models (ELWAY/QBERT, DVOA, PFF) or raw play-by-play:** rejected to keep zero external API cost, avoid scraping risk, protect single-instance SQLite size, and stay within pure-Go CSV ingest.
- **Non-null defaults for NGS columns:** rejected in favor of nullable `REAL` columns so low-volume players and missing weeks stay absent and do not drag averages toward zero; real zero weeks still count.
- **A full advanced-stats table:** rejected in favor of market-scoped tiles and bar-tap details to preserve the five-second phone read.
- **Feeding new stats into analyzer grades:** rejected because sportsbooks already price tracking data, and the product promise keeps research neutral and grade math untouched.
- **Loading team style for every research request:** rejected; `IncludeStyleMatchup` gates the query to the full bet research page so pick-time and slip-leg previews skip it.
- **Overwriting stored expected-opportunity / NGS columns on a failed feed:** rejected; the sync preserves existing columns and tests recovery and later failures.

## Implementation notes

- The plan's tile cap forces a priority order: advanced tiles fill the four-slot card before base position tiles, and receiving or rushing markets drop lower-priority tiles at the cap.
- NGS rows only decorate existing player-week rows. Unmatched GSIS IDs, `week <= 0` aggregates, and other seasons are skipped; without a matching player week, the NGS values are not stored.
- Team style rows are gated per team and metric: a side without data shows `—` with no rank or bar, missing teams are excluded from league ranks, and a row disappears when neither team has the metric (including Week 1, where no prior team weeks exist).
- Team style rows read the freshness-gated `TeamDefenseProfile`, so league ranks and the EPA block share one owner, and clean games count in the sack and pass-rush averages.
- Defensive box stats are parsed during ingest but not stored in migration 0051, matching the design's additive column list; this is intentional, not a sync failure.
- `Exp INTs` uses an empty `TermSlug` because the glossary has no dedicated entry for it; `Def Snap %` points at the dedicated `def-snap-share` entry rather than the offensive `snap-share` term.

## Follow-ups

- Fix `docs/reference/routes.md:544`: the `/build/bet` market-scoped tile list omits Time to Throw, Tight-Window %, and Exp INTs, all of which `buildMarketUsageTiles` still emits for passing markets (`Exp INTs` on `PASS_INT`). Add those three terms to the parenthetical so the route reference matches the tiles and the docs hub's inline term list.
- Add a `def-snap-share`-style dedicated glossary entry and `TermSlug` for `Exp INTs` so its passing-market tile gets a one-tap `term-tip` explainer like the other advanced tiles.
