---
id: adr-sweat-autopsy-weekly-recap
title: Post-Game Sweat Autopsy and Weekly Club Recap
type: decision
summary: Add a deterministic Post-Game Sweat Autopsy on settled slips and a Weekly Club Recap with weekly superlatives and client-captured share cards across Co-Op, Versus, and Pick-Em.
area: slips
touched:
    - GLOSSARY.md
    - internal/db
    - internal/lease
    - internal/progress
    - internal/record
    - internal/web
    - web/static
    - web/templates
related:
    - glossary
    - record-book
    - routes
    - slips
closed: "2026-12-22"
builds_on:
    - adr-slip-modes-versus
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

## Overview

### Before

```mermaid
flowchart TD
  Settled["Settled Co-Op & Versus slips<br/>+ Pick-Em results"] --> SlipView["Slip page: static curve + result"]
  Settled --> RB["Season Record Book tabs"]
  SlipView --> Share["Per-slip share card only<br/>(#slip-share-card)"]
```

### After

```mermaid
flowchart TD
  Settled["Settled Co-Op & Versus slips<br/>+ Pick-Em results (batched SQLite reads)"]
  Autopsy["Sweat Autopsy builder<br/>peak/dip · biggest swing · deciding leg"]
  Recap["Weekly Club Recap builder<br/>cross-mode rollups + 5 weekly superlatives"]
  SlipView["Settled slip & public /s/{token}<br/>with inline Sweat Autopsy"]
  RecapView["GET /recap?week=<br/>(linked from Week overview & Record Book)"]
  ShareJS["Generalized [data-share-card-image] capture<br/>(#slip-share-card, #slip-autopsy-share-card, #recap-share-card)"]
  Settled --> Autopsy
  Settled --> Recap
  Autopsy --> SlipView
  Autopsy --> Recap
  Recap --> RecapView
  SlipView --> ShareJS
  RecapView --> ShareJS
```

## Consequences

- **Easier:** Sharing post-game stories in group chat takes one tap instead of tab-hopping and manual screenshots.
- **Easier:** New PNG share targets reuse `[data-share-card-image]` attributes instead of duplicating `html2canvas` capture code.
- **Easier:** Manual leg-grade overrides show up immediately on autopsies and weekly recaps because everything computes on read with zero schema migrations.
- **Harder:** Future weekly awards must keep mode boundaries explicit—Co-Op-only for `Terrorist of the Week`, `Cardiologist's Nightmare`, and `Brutal Beat`, Versus-only for `House Slayer`, and cross-mode for `Weekly MVP`.
- **Harder:** Client-side PNG capture via `html2canvas` must keep inline SVGs, CSS variables, and private-wager exclusions intact across mobile browsers.
- **Revisit:** Quiet Sundays with no live viewers leave auto-graded slips without in-game snapshots, omitting live-swing stats and awards until live viewing occurs.
- **Revisit:** `docs/concepts/record-book.md` sits right at its 250-line concept doc budget after adding recap documentation; split or compact it before adding more record-book features.

## Alternatives considered

- **Materialized weekly recap table and Monday cron job:** Rejected because it adds a scheduled job beyond the free-tier guardrail and risks stale summaries after manual leg-grade overrides.
- **LLM-generated recap copy and award blurbs:** Rejected because it violates the deterministic plain-Go product rule and adds latency, cost, and unpredictable tone.
- **Server-side PNG rendering:** Rejected because headless-browser rendering adds Cloud Run memory and CPU overhead and risks drifting from the active client theme.
- **Unauthenticated public perma-link for Weekly Club Recap:** Rejected to keep recap visibility strictly group-scoped; members share captured PNGs instead, and only per-slip capability links (`/s/{token}`) stay public.

## Implementation notes

- **Unwatched auto-graded snapshot pairs:** The design originally allowed `HasSnapshots` when at least two snapshots existed with a non-terminal or terminal live point. Auto-graded slips still write `[SCHEDULED, CASHED]` or `[SCHEDULED, BUSTED]` pairs when nobody watched live, which caused pre-game implied odds to appear as live peaks or dips and falsely trigger `Brutal Beat` and `Cardiologist's Nightmare`. `hasUsableAutopsySnapshots` now requires at least one non-`SCHEDULED`, non-terminal snapshot, and the `SCHEDULED` fallback in extreme extraction was removed so unwatched slips degrade cleanly to `HasSnapshots: false`.
- **Public share delegation and capture boundaries:** The public share route already delegates to the main slip page loader, so attaching `Autopsy` there wired `/s/{token}` automatically with no separate share-handler change. Share embeds keep the autopsy body compact and omit the `#slip-autopsy-share-card` capture wrapper to avoid nested buttons and duplicate DOM IDs.
- **Share feedback fallback:** Because the existing share dialog partial uses `data-share-feedback` without an element `id`, `resolveShareFeedback` checks the button's `data-share-feedback` selector first, then `#slip-share-feedback`, then `#slip-share-dialog [data-share-feedback]`.
- **Limits:** Slips with no live in-game snapshot show only the deciding leg and a snapshot-free headline, and never qualify for live-swing weekly awards. Personal dollar wagers and admin controls are excluded from every capture target by template structure. Client-side `html2canvas` rendering of SVG charts and theme colors is not covered by Go unit tests.

## Follow-ups

- Manually verify settled slip Autopsy, `GET /recap`, and downloaded PNGs from **Share Autopsy** and **Share Recap** at 375 px phone width in sandbox mode, checking layout clipping, theme colors, inline SVG rendering, and absence of personal wagers.
- Split or reorganize `docs/concepts/record-book.md` if future Record Book or recap features push it past the 250-line concept doc budget.
- Evaluate whether to sample a minimal live snapshot checkpoint for quiet games if unwatched Sundays leave `Brutal Beat` and `Cardiologist's Nightmare` empty too often.
