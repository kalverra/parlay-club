---
id: adr-research-signal-vs-noise
title: Signal vs. Noise context in bet research
type: decision
summary: Surface already-synced expected opportunity and quarterback accuracy data as a neutral Signal vs. Noise driver in bet research to counter small-sample L5 recency bias.
area: board-and-research
touched:
    - internal/analyzer
    - internal/web
related:
    - analyzer
    - routes
    - slips
closed: "2026-12-21"
---

# Signal vs. Noise context in bet research

## Context

Bet research currently answers *"Why this line is here"* with a player's last-five median and hit rate, snap and target
or carry share, injury status, opponent defense rank, and weather. That works for volume and matchup context, but raw
last-five results invite classic small-sample recency bias:

- A receiver who hit an Over in four of five games on two 50-yard broken plays or unsustainable touchdown luck looks
  identical to a receiver earning heavy target volume week after week.
- A player coming off two quiet box scores despite strong expected yardage and red-zone looks reads cold on an L5 chart,
  even when the underlying role says the line is holding firm for a reason.
- Quarterback passing props show raw yards without indicating whether recent production came from accurate throwing or
  lucky yards after catch.

The app already downloads and caches weekly `nflverse` expected opportunity (expected passing, rushing, and receiving
yards, receptions, and touchdowns) alongside quarterback completion percentage over expected (`CPOE`), and already
computes recency-weighted player summaries in memory—yet none of those numbers appear anywhere on the inline preview or
detailed bet research page.

```mermaid
flowchart LR
  NV["nflverse weekly sync<br/>expected yards/TDs + CPOE"] --> Cache["Cached player signals"]
  Cache --> Usage["Snap, target, carry share (shown)"]
  Cache -. "unused today" .-> Hidden["Expected opportunity & CPOE"]
  Logs["L5 box scores (shown)"] --> Preview["Research preview & bet page"]
  Usage --> Preview
```

## Goals and non-goals

**Why now:** All underlying data is already synced for free, stored in SQLite, and loaded into the research path.
Surfacing it finishes the *"Why this line is here"* story with zero new external requests and directly addresses the
most common trap when reading five-game prop charts.

**Goals:**

- Add a neutral **Signal vs. Noise** driver row to the shared bet research story (shown in both the inline preview and
  the detailed bet research view) when expected opportunity or quarterback accuracy data exists for that player and
  market:
  - For yardage and reception props, compare recent actual production against expected production from opportunity to
    show whether output has run hot, run cold, or tracked volume closely.
  - For touchdown props (including anytime touchdowns), compare recent actual touchdowns against expected touchdowns so
    short-term TD variance stands out clearly.
  - For quarterback passing props, pair expected passing output with `CPOE` to separate repeatable throwing efficiency
    from noisy box-score swings.
- Keep the framing strictly factual and neutral—explaining why the market line may sit above or below a player's L5 box
  scores, never scoring the leg, never claiming an edge, and never resurrecting priced-in pick-board pills.
- Fail soft when `nflverse` expected opportunity is missing, zero-sample, or unsupported for a market (such as defensive
  or kicking props), omitting the row cleanly.
- Spend zero paid odds credits and add no new database tables or background sync jobs.

**Non-goals:**

- Putting expected opportunity, `CPOE`, or "buy low / sell high" badges on the pick board or Research explorer cards.
- Feeding expected opportunity or `CPOE` into **Hit chance**, **Price tag**, **Parlay grade**, or the construction
  linter.
- Building a predictive projection model or recommending Over vs. Under sides.
- Changing `nflverse` sync schedules, schema, or player-matching rules.

## Decision

Extend the existing shared bet-story builder to emit one compact, neutral **Signal vs. Noise** context row from
already-loaded recency-weighted expected opportunity and `CPOE` signals, rendered automatically by both the inline
research preview and the detailed bet page.

```mermaid
flowchart LR
  subgraph Before
    B1["Cached player signals"] --> B2["Usage row only<br/>(snaps, targets, carries)"]
    B3["L5 logs"] --> B4["Bet story (preview + detail)"]
    B2 --> B4
  end
  subgraph After
    A1["Cached player signals"] --> A2["Usage row<br/>(snaps, targets, carries)"]
    A1 --> A5["Signal vs. Noise row [new]<br/>actual vs. expected output + CPOE"]
    A3["L5 logs"] --> A4["Bet story (preview + detail)"]
    A2 --> A4
    A5 --> A4
  end
```

Adding one neutral driver to the existing bet story beats putting new tags on the pick board or explorer cards because
row badges imply a hidden edge over the sportsbook line, which the club explicitly removed to keep picking honest.
Surfacing actual-versus-expected opportunity directly beats computing a custom regression projection or modifying
**Price tag** scores because sportsbooks already price expected volume; the value to a friend browsing L5 charts is
understanding *why* the line disagrees with recent box scores rather than pretending to beat closing odds. Using the
already-cached recency-weighted player signals beats adding new queries or API sources because it stays instant and
zero-credit on every preview tap.

`complexity: low` fits because the work is local to the existing research story builder and player signal presentation,
follows the established driver-row pattern, and introduces no new seams or cross-package invariants. `risk: low` fits
because the change is read-only display logic with zero schema or grading impact, fails soft when signals are absent,
and is directly verifiable with deterministic unit and handler tests.

## Overview

`buildBetLineStory` now reads recency-weighted expected opportunity and QB `CPOE` from `analyzer.PlayerStats.EWMA` (computed from the already-loaded `nflverse_player_weeks` slice) and emits one neutral **Signal vs. noise** driver row for both `GET /research/bet/preview` and `GET /research/bet`. Healthy `"No designation"` injury rows drop when more than 5 drivers exist, and the cap rose from 5 to 6 so matchup and weather context never get crowded out.

### Before

```mermaid
flowchart LR
  NW["nflverse_player_weeks"] --> LS["analyzer.loadSignals"]
  LS --> PS["analyzer.PlayerStats<br/>Position, Games, Usage"]
  LS -. "unused for story" .-> EWMA["BuildPlayerEWMAUsage"]
  PS --> Story["web.buildBetLineStory<br/>(max 5 drivers)"]
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

### After

```mermaid
flowchart LR
  NW["nflverse_player_weeks"] --> LS["analyzer.loadSignals"]
  LS --> PS["analyzer.PlayerStats<br/>+ EWMA (*PlayerEWMAUsage)"]
  PS --> Usage["lineContextRoleAndUsage"]
  PS --> SVN["lineContextSignalVsNoise<br/>actual vs. expected + CPOE"]
  Usage --> Story["web.buildBetLineStory<br/>(drop healthy injury > 5, max 6)"]
  SVN --> Story
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

## Consequences

- **Easier:** Readers checking an L5 prop chart can now tell whether recent production ran hot, ran cold, or tracked volume—and whether QB passing output matches `CPOE`—with zero extra DB queries or paid API credits.
- **Easier:** Both the inline preview and the full bet page share one pure, fail-soft driver helper (`Tone: ""`), keeping framing neutral.
- **Harder:** An expanded inline `<details>` preview can now render up to 6 driver rows on phones when a player also carries an active injury designation.
- **Revisit:** Revisit the `±0.15` relative yardage/reception threshold and `±0.35` absolute TD threshold if real-season props show the copy reading too noisy or too flat.

## Alternatives considered

- **Pick-board or Research explorer badges:** Rejected because row pills imply a hidden edge over the sportsbook line, which the club avoids to keep picking honest.
- **Custom regression projections or feeding EWMA/CPOE into Hit chance, Price tag, or Parlay grade:** Rejected because sportsbooks already price expected volume; the value is explaining *why* a line disagrees with recent box scores rather than claiming to beat closing odds.
- **New DB queries or external data sources:** Rejected because `nflverse_player_weeks` is already loaded in `analyzer.loadSignals` on every research lookup.
- **Keeping the 5-driver cap unchanged:** Rejected because adding **Signal vs. noise** would crowd out matchup rank or weather on outdoor games; dropping healthy `"No designation"` rows above 5 and raising the cap to 6 keeps both active injuries and game-environment rows intact.

## Implementation notes

- **Plan deviation:** The design assumed `analyzer.PlayerStats` already carried `EWMA` populated by `loadSignals`. It only had `Position`, `Games`, and `Usage`, so `EWMA *PlayerEWMAUsage` was added to `PlayerStats` and computed via `BuildPlayerEWMAUsage(ordered)` from the slice already loaded in that loop.
- **Doc sync:** The final review caught that `docs/reference/routes.md` still listed the old 5-driver cap; it was updated to 6 alongside `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.
- **Limits:** Only player markets with a matching `FFOpportunity` expected column emit a row (`PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `ANYTIME_TD`). Players with fewer than 3 `nflverse` games or zero expected opportunity omit the row silently, and `CPOE` only appends on QB passing markets when non-zero.

## Follow-ups

None.
