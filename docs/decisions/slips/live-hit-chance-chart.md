---
id: adr-live-hit-chance-chart
title: Live hit chance chart and leg sparklines
type: decision
summary: Record live hit chance snapshots during free ESPN refreshes and render a slip-level hit chance chart with per-leg sparklines and tap-to-overlay toggles on live and settled slip views.
area: slips
touched:
    - cmd/server
    - internal/db
    - internal/db/migrations
    - internal/progress
    - internal/refresh
    - internal/sandbox
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - odds-math
    - sandbox-replay
    - schema
    - slips
closed: "2026-12-13"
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

## Overview

```mermaid
flowchart LR
  Tick["Free live refresh / auto-grade"] --> Eval["Evaluate live hit chance"]
  Eval -->|"1% deadband or state change<br/>(active/graded slips; live legs only)"| Store[("live_prob_snapshots")]
  Store --> Chart["Pure Go SVG builder"]
  Chart --> Hero["Hero chart + leg toggle chips"]
  Chart --> Spark["Per-leg inline sparklines"]
  Hero <-->|"tap to overlay (0–100%)"| Spark
```

## Consequences

- Easier: Following how a parlay swung during Sunday games and replaying settled or shared slips with zero extra paid API calls or background jobs.
- Easier: Testing multi-window gap compression, dual Y-scales, and sparkline geometry in pure Go without database or browser setup.
- Harder: Live and grading refreshes perform extra SQLite reads and writes per active slip, and Litestream replicates snapshot history across Sundays.
- Harder: Preserving an active leg overlay across 25-second HTMX partial swaps relies on client-side state matching DOM data attributes in shared partials.
- Revisit: The 100 bps (1%) deduplication deadband if curves feel too coarse on long-shot parlays or too dense on busy slates.

## Alternatives considered

- **Plot all leg curves on the hero chart by default:** Rejected because four or more overlapping lines crowd a 375px screen and squash low-probability parlay curves near zero against 40%–85% leg lines.
- **Run a scheduled background poller for continuous curves:** Rejected because keeping Cloud Run awake or adding a 1-minute scheduler breaks the free-tier scale-to-zero guardrail; viewer-driven capture costs zero extra compute.
- **Use a client-side JS charting library:** Rejected to avoid bundle weight and hydration flicker during 25-second HTMX swaps in favor of server-rendered inline SVG.

## Implementation notes

- **Gate `SyncLive` capture on live legs:** Evaluating all non-final slips on every live tick would have written snapshots for legacy settled slips with no history; live capture now requires at least one live leg, while `syncGrade` still records terminal transitions.
- **Omit unstarted legs until kickoff:** Anchoring `SCHEDULED` late-window legs at an earlier window's timestamp compressed their sparklines and overlays into long flatlines; unstarted legs are skipped in both live capture and sandbox seeding until they go live or settle.
- **Sandbox stage seeding:** A single `RunOnce` pass only produced one point per reset, so stage transitions explicitly clear and seed chronological curves to match scripted manual grades.
- **Viewer-dependent coverage:** Periods with no active viewer stream have no intermediate snapshots and appear as compressed gaps (`> 20m`) with dashed break markers; slips with fewer than two snapshots omit the chart.

## Follow-ups

- Propose a retention or pruning policy for `live_prob_snapshots` on old settled slips if database size starts slowing Litestream restores.
- Add an automated browser test for `htmx:afterSwap` leg-overlay persistence in `web/static/app.js`, which is currently verified only by manual sandbox checks.
