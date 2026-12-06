# Close-out

## Overview

```mermaid
flowchart LR
  Plays["Cached ESPN plays"] --> Eval["Evaluate all matching legs per play"]
  Eval --> Sentiment["Net parlay sentiment (helps / hurts / mixed / neutral)"]
  Eval --> Impacts["Per-leg impact summaries"]
  Sentiment --> Dots["Interactive timeline dots"]
  Sentiment --> Rows["Notable play rows (slip and share views)"]
  Impacts --> Popover["Hover, focus, and tap popover (clamped to card and viewport)"]
  Dots --> Popover
```

## Consequences

- `Easier:` Reading live game feeds at a glance without mentally inverting colors for unders, opponent scores, or same-game leg conflicts.
- `Easier:` Auditing or adding market polarity rules, because directional evaluation, `TEAM_TOTAL` team scoping, and multi-leg sentiment aggregation live in one deterministic Go module.
- `Harder:` Preserving live game card clipping rules, because `data-live-game` cards must omit `overflow-hidden` so upward-opening popovers stay visible, and delegated JS must clamp popovers and clean them up across `htmx:beforeSwap`.
- `Revisit:` Tap ergonomics for adjacent dots in high-scoring games on narrow phone screens if overlapping markers become hard to select.

## Alternatives considered

- **Native HTML `title` tooltips:** Rejected because native tooltips cannot render multi-line per-leg impacts, lag on desktop hover, and do not work on touchscreens.
- **Per-play win-probability re-simulation:** Rejected because ESPN's `/summary` drives feed lacks running player box-score snapshots at every historical play; deterministic directional rules avoid noisy estimates and extra API calls.
- **Client-side popover rendering from `data-*` JSON:** Rejected in favor of server-rendered hidden popover markup inside each marker wrapper, avoiding JS HTML escaping and keeping layout in Tailwind utilities testable from Go.

## Implementation notes

- `data-live-game` `<section>` cards on both the slip panel and public share views used `overflow-hidden`, which clipped upward-opening popovers; `overflow-hidden` was removed from those cards during implementation.
- `TEAM_TOTAL` matchers now scope to the backed team when known instead of matching every score or turnover in the game, and team-dependent markets (`SPREAD`, `ML`, `TEAM_TOTAL`) fall back to `neutral` when ESPN omits `TeamAbbrev`.
- Client-side hover/focus/tap wiring, `Escape`/outside-tap dismissal, and viewport clamping are checked by static JS/CSS assertions and rendered HTML tests rather than a live browser runner.

## Follow-ups

- Verify crowded timeline dot tap targets and upward popover clamping visually in the offline Sunday sandbox at 375px phone width on a high-scoring game.
