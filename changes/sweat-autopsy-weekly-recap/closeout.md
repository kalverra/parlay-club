# Close-out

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
