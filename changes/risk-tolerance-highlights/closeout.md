# Close-out

## Overview

```mermaid
flowchart LR
  Toggle["Strip Toggle / ?risk= (Safe, Balanced, Longshot)"] --> Handler["GET /slips/{id}/highlights"]
  Signals["Cached Board Signals"] --> Selector["board.SelectHighlights"]
  Slip["Open Slip Legs"] --> Selector
  Handler -->|"ParseRiskMode + optional game"| Selector
  Selector -->|"Hit.Prob bands + RipOff excluded + Safe 2-leg cap"| Strip["highlights-strip (outerHTML swap preserving ?risk=)"]
```

## Consequences

- **Easier:** Members can switch between Safe, Balanced, and Longshot builds on open slips and pick-board game detail without changing analyzer rules or database schema, and `board-updated` refreshes keep the active mode.
- **Harder:** Highlight selection now branches across three mode thresholds and fallback tiers, so future ranking or combo changes must be verified across all three modes and within the 100 ms full-slate fit latency budget.
- **Revisit:** Stateless `?risk=` selection if members later ask for a saved default risk mode across sessions or devices.

## Alternatives considered

- **Relaxing `chalk_tax` in the analyzer for Safe mode:** Rejected because heavy chalk is poor parlay value; keeping `PriceTagRipOff` excluded forces Safe mode to surface well-priced favorites rather than chalk traps.
- **Folding `Hit` probability into `Price tag` scoring:** Rejected so `Price tag` stays a pure measure of market-price quality while `board.SelectHighlights` handles risk-band filtering.
- **Storing risk mode per user or slip in SQLite:** Rejected because risk appetite changes week to week and slip to slip; a stateless query parameter avoids migrations and stale state.

## Implementation notes

- `design.md` referred to `Report.Chance.Prob`, but `analyzer.LegReport` exposes it as `Report.Hit.Prob`.
- Empty `#slip-highlights` responses depend on slip state: closed or full slips return an empty body, whereas unseeded boards or empty balanced results keep the `#slip-highlights` HTMX wrapper so `board-updated` continues firing.
- Single-game slates with no `Good Price` (or Safe `Fair Price` fallback) legs in the active hit-chance band fall back to a mode-specific empty message rather than admitting `PriceTagRipOff` chalk.

## Follow-ups

None.
