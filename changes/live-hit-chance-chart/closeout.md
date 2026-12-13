# Close-out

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
