---
slug: research-signal-vs-noise
status: implementing
created: "2026-12-21"
summary: Surface already-synced expected opportunity and quarterback accuracy data as a neutral Signal vs. Noise driver in bet research to counter small-sample L5 recency bias.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-21T19:23:02Z"
area: board-and-research
complexity: low
risk: low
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
