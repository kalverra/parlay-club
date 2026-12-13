---
slug: live-hit-chance-chart
status: implementing
created: "2026-12-13"
summary: Record live hit chance snapshots during free ESPN refreshes and render a slip-level hit chance chart with per-leg sparklines and tap-to-overlay toggles on live and settled slip views.
area: slips
complexity: medium
risk: medium
---

# Live hit chance chart and leg sparklines

## Context

Today, the live slip view shows only two numbers for a parlay and each leg: the pre-game hit chance and the current live
hit chance, plus a progress bar. Every live refresh computes the current percentage on the fly and discards the previous
value.

```mermaid
flowchart LR
  ESPN["Free ESPN live tick"] --> LiveEval["Live progress evaluation"]
  LiveEval --> Now["Current % only<br/>(prior values discarded)"]
```

Every Sunday during games, members watching a slip lose the narrative of how the ticket moved—whether a parlay was
cruising at 75% before a late turnover or climbed back from 4% on a fourth-quarter touchdown. Once a slip settles, there
is no visual replay of how close the club came.

## Goals and non-goals

**Goals:**

- Record lightweight, deduplicated hit chance snapshots for a slip and its legs during existing free live refreshes and
  grading transitions, with zero extra paid API calls and no background polling outside active viewer streams.
- Show a phone-first **Slip hit chance** line chart in the live slip hero card, anchored to the pre-game baseline, with
  compressed dead time across multi-window Sunday slates.
- Show a compact inline sparkline on each live or settled leg row so every leg's trajectory is scannable without
  crowding the main chart.
- Let a user tap any leg chip or leg row to overlay that leg's dashed curve on the main chart (switching the vertical
  axis to 0–100%) and tap again to return to the slip-only view.
- Preserve the chart on settled slips (and public share links) as a post-game sweat replay when snapshots were captured.

**Non-goals:**

- Adding background cron jobs or keeping Cloud Run instances awake to record snapshots when nobody has a slip open.
- Backfilling historical hit chance curves from ESPN play-by-play logs when a game runs with no viewers connected.
- Fetching live sportsbook odds or live prop feeds; the chart uses the existing deterministic live progress engine only.
- Shipping a heavy client-side charting library; charts render as lightweight inline SVG with minimal vanilla
  interaction for leg overlays.

## Decision

Store deduplicated hit chance snapshots on each live refresh and render a hero slip chart with per-leg inline sparklines
and tap-to-overlay leg toggles.

### Before

```mermaid
flowchart TD
  Tick["Free live refresh"] --> Eval["Evaluate current hit chance"]
  Eval --> Hero["Slip hero<br/>Before % · Now % · progress bar"]
  Eval --> Legs["Leg rows<br/>stat · clock · Before % -> Now %"]
```

### After

```mermaid
flowchart TD
  Tick["Free live refresh / grade"] --> Eval["Evaluate live hit chance"]
  Eval -->|"on meaningful change"| Store["Snapshot history (NEW)"]
  Store --> HeroChart["Slip hero chart (NEW)<br/>slip curve + pre-game line + leg toggle chips"]
  Store --> Spark["Leg rows + sparklines (NEW)<br/>compact trend + tap to overlay on hero chart"]
```

**How it works at a high level:**

- **Snapshot capture:** Whenever a viewer-driven live refresh updates a week's live games or auto-grades a final game,
  the server evaluates affected live slips and appends a snapshot only when the slip or a leg moves meaningfully (or
  changes state, such as cashing or busting). Pre-game kickoff and final settlement anchor the start and end of each
  series.
- **Separate scales by default:** Because a multi-leg parlay's combined hit chance starts low (often 5%–20%) while
  individual legs live around 40%–85%, plotting all curves on one chart squashes the slip line at the bottom and creates
  spaghetti at phone width. Showing the slip curve alone in the hero card and giving each leg a small inline sparkline
  keeps both readable on a 375px screen.
- **Tap-to-overlay comparison:** Tapping a leg chip under the hero chart (or tapping a leg's sparkline) overlays that
  leg's dashed curve on the hero chart at a 0–100% scale so members can see which leg drove a swing.
- **Multi-window time axis:** Parlays often span 1:00 PM, 4:05 PM, and prime-time kickoffs. Plotting snapshots across
  compressed active-game time (with subtle window breaks instead of empty multi-hour flatlines) keeps the chart readable
  across a full Sunday.

**Why this beats the alternatives:**

- *Versus plotting all legs and the slip on one combined chart by default:* Four or more overlapping lines turn
  unreadable at phone width, and the combined parlay curve gets flattened near zero against individual leg percentages.
- *Versus running a scheduled background poller so no time windows have gaps:* Keeping Cloud Run awake or adding a
  1-minute scheduler violates the free-tier single-instance guardrail; viewer-driven snapshots cost zero extra compute
  and still capture the full sweat whenever anyone is watching.
- *Versus shipping a third-party JS charting library:* Inline SVG rendered by the server keeps bundle size tiny, works
  cleanly with HTMX partial swaps, and avoids client-side hydration flicker on 25-second live updates.
- **Complexity (`medium`):** Coordinating snapshot persistence, deduplication across concurrent live refreshes,
  multi-window SVG curve layout, and stateful leg-overlay selection across HTMX swaps spans storage, refresh, progress,
  and web rendering without altering core grading or odds math.
- **Risk (`medium`):** Snapshot writes sit on the live refresh hot path and add a new SQLite table that must stay small
  under Litestream replication, while SVG leg-overlay state across HTMX swaps relies on light client-side DOM handling
  that is only partially exercised by Go handler tests.
