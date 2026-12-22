---
slug: sweat-autopsy-weekly-recap
status: implementing
created: "2026-12-22"
summary: Add a deterministic Post-Game Sweat Autopsy on settled slips and a Weekly Club Recap with weekly superlatives and client-captured share cards across Co-Op, Versus, and Pick-Em.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-22T17:52:05Z"
depends_on:
    - slip-modes-versus
area: slips
complexity: medium
risk: medium
---

# Post-Game Sweat Autopsy and Weekly Club Recap

## Context

Today, once Sunday's games end, a settled slip shows its final result, a Process vs. Outcome badge, and a static live
hit-chance curve, and then the app goes quiet until next week's slate opens. None of the best group-chat moments get
pulled together in one place: how close a busted parlay came before it collapsed, which single play broke or saved the
ticket, who delivered the week's clutch call or sole-killer bust, or who won the week across Co-Op parlays, Versus
matches, and Pick-Em.

```mermaid
flowchart LR
  Snaps["Live probability snapshots<br/>& notable plays"] --> Slip["Settled slip page<br/>(curve & badges only)"]
  Modes["Graded Co-Op, Versus,<br/>and Pick-Em results"] --> Tabs["Separate tabs<br/>no weekly wrap-up"]
  Tabs --> Chat["Manual screenshots<br/>for group chat"]
```

All of the underlying facts—recorded probability curves, play-by-play swing notes, graded legs, Versus podiums, and
Pick-Em scores—already sit in SQLite. Members still have to scrub charts and hop across tabs on Monday morning to piece
together what happened and share it with the club.

## Goals and non-goals

**Why now:** Live probability snapshots with play-impact notes, Process vs. Outcome replay grades, client-side
share-card capture, Pick-Em, and Versus leaderboards are already built or landing in `slip-modes-versus`. Turning that
stored data into post-game storytelling and shareable recaps adds high social value with zero extra paid API spend and
zero LLM calls.

**Goals:**

- Add a compact **Post-Game Sweat Autopsy** card on settled slips summarizing peak live hit chance before a bust (or
  lowest survival dip before a win), the biggest single probability swing and its recorded play note, and the deciding
  leg and owner (highlighting the sole killer on one-leg busts or the longest winning leg on cashes). Degrade cleanly
  when a slip has no recorded live snapshots.
- Add a **Weekly Club Recap** view reachable from the week overview and Record Book whenever a week has settled results,
  combining the group's Co-Op record and Units P/L, Versus winners and record against The House, and Pick-Em weekly
  winner(s) into one phone-first screen.
- Crown deterministic **Weekly Superlatives** from that week's graded results and live snapshots—including
  **Weekly MVP** (top individual leg hit rate or longest cashed leg), **Cardiologist's Nightmare** (cashed after the
  deepest live drop), **Brutal Beat** (highest live peak before losing), and **Terrorist of the Week** (sole-losing leg
  on a lost Co-Op slip)—in the app's sharp-friend, never-scolding tone, omitting any award without a qualifying entry
  that week.
- Support one-tap **Share Card** image capture for both the Weekly Club Recap and the Post-Game Sweat Autopsy, reusing
  the existing client-side capture flow and native share sheet while omitting private personal wagers and admin
  controls.
- Keep every calculation deterministic plain Go over cached SQLite data, with zero external API calls, zero SSE streams,
  and no new scheduled jobs.

**Non-goals:**

- Writing recap copy with an LLM or adding any external API integration.
- Sending automated Monday morning push notifications or adding a new scheduled reminder job.
- Exposing unauthenticated public perma-links for the Weekly Club Recap (members share captured images; only per-slip
  capability links remain public).
- Changing live probability sampling, Parlay grade formulas, Process vs. Outcome classification, or season-long Record
  Book tags.

## Decision

Compute Post-Game Sweat Autopsies and Weekly Club Recaps deterministically on demand from existing settled slips, live
probability snapshots, Versus rankings, and Pick-Em results, paired with client-captured share cards.

### Before

```mermaid
flowchart TD
  Settled["Settled Co-Op & Versus slips<br/>+ Pick-Em results"] --> SlipView["Slip page: static curve + result"]
  Settled --> RB["Season Record Book tabs"]
  SlipView --> Share["Per-slip share card only"]
```

### After

```mermaid
flowchart TD
  Settled["Settled Co-Op & Versus slips<br/>+ Pick-Em results"]
  Autopsy["Sweat Autopsy builder (NEW)<br/>peak/dip · biggest swing · deciding leg"]
  Recap["Weekly Club Recap builder (NEW)<br/>cross-mode summary + weekly superlatives"]
  SlipView["Settled slip & share card (updated)"]
  RecapView["Weekly Recap screen (NEW)<br/>reachable from Week & Record Book"]
  ShareImg["Client-captured Recap image (NEW)<br/>reuses browser share-card flow"]
  Settled --> Autopsy
  Settled --> Recap
  Autopsy --> SlipView
  Recap --> RecapView
  RecapView --> ShareImg
```

**Why this beats the alternatives:**

- *On-demand computation from SQLite vs. a materialized recap table and Monday cron job:* Computing recaps on read stays
  inside the single-instance, zero-extra-scheduled-job guardrail, reflects manual leg-grade overrides immediately, and
  avoids stale stored summaries.
- *Deterministic Go award rules vs. LLM-generated summaries:* Plain Go thresholds and copy tables stay fast, free,
  testable, and faithful to the deterministic-only product rule while matching the sharp-friend tone of the analyzer and
  Record Book tags.
- *Client-side image capture vs. server-side PNG rendering:* Reusing the existing browser capture flow preserves active
  themes, logos, and typography without adding headless-browser memory or CPU overhead on Cloud Run.
- **Complexity (`medium`):** Combines probability-snapshot swing extraction, cross-mode weekly aggregation across Co-Op,
  Versus, and Pick-Em, deterministic superlative tie-breaking, and reusable share-card capture across settled slip, week
  overview, and Record Book surfaces.
- **Risk (`medium`):** Read-only over cached settled data with zero schema mutations or paid API spend so blast radius
  stays contained to post-game views, while client-side image capture and responsive phone share layouts rely partially
  on manual verification rather than Go unit tests.
