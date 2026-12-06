---
id: adr-live-timeline-play-impact
title: Parlay-aware live timeline dots and play impact
type: decision
summary: Evaluate each live timeline play against the slip's legs so dots and play rows reflect whether the play helped or hurt the parlay, with an interactive hover and tap popover explaining what happened and why.
area: slips
touched:
    - internal/live
    - internal/progress
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - slips
closed: "2026-12-06"
---

# Parlay-aware live timeline dots and play impact

## Context

Every live and final game card on a slip shows a 4-quarter progress bar with dots for notable plays that matched legs in
that game. Today those dots fall short in two ways:

- **Hovering does nothing.** The marker overlay blocks pointer events, so hovering or tapping a dot cannot even reveal
  the native browser tooltip. Even if it could, the tooltip only shows raw play-by-play text, never how the play
  affected the parlay.
- **Colors ignore the parlay.** Dots and play rows color every scoring play green and every turnover red. If the parlay
  backs the under, a touchdown shows up green even though it hurts the ticket. If the parlay backs Team A, an opponent
  touchdown shows up green and an opponent interception shows up red—completely backwards.

```mermaid
flowchart LR
  Plays["Game plays"] --> Match["Match to slip legs"]
  Match --> Generic["Generic color<br/>score = green, turnover = red"]
  Generic --> Overlay["Pointer-blocked dots<br/>(hover/tap disabled)"]
  Generic --> List["Notable plays list"]
```

## Goals and non-goals

**Goals:**

- Evaluate every matched play against the specific legs it touches using deterministic Go rules, producing a clear
  parlay sentiment: helped (green), hurt (red), mixed (when a play helps one leg and hurts another on the same slip), or
  neutral.
- Make every timeline dot interactive on desktop (hover and keyboard focus) and phone (tap), opening a compact popover
  that shows the clock, team, exact play text, and a plain-language summary of how it affected each matched leg on the
  parlay.
- Use the same parlay-aware coloring in both the timeline dots and the notable plays list on live slip views and shared
  slip views.
- Keep all calculations deterministic and local to the already-cached ESPN play-by-play data with zero extra API calls.

**Non-goals:**

- Computing exact per-play win-probability deltas by re-running the live probability model after every historical play.
- Adding LLM-generated commentary or prose summaries.
- Showing plays that do not match any leg on the slip.

## Decision

Evaluate each matched play's directional impact per leg during play matching, assign a net parlay sentiment for
coloring, and replace the pointer-blocked dot overlay with an interactive hover/tap popover that explains both what
happened and how it affected the parlay.

### Before

```mermaid
flowchart LR
  Box["Cached box score plays"] --> Filter["Any leg matches?"]
  Filter --> Color["Generic flag color<br/>ScoringPlay / Turnover"]
  Color --> Dots["Static dots<br/>pointer-events-none"]
  Color --> Feed["Play list"]
```

### After

```mermaid
flowchart LR
  Box["Cached box score plays"] --> Eval["Match + evaluate impact per leg (NEW)"]
  Eval --> Sentiment["Net parlay sentiment<br/>helps / hurts / mixed / neutral (NEW)"]
  Eval --> Summary["Per-leg impact notes (NEW)"]
  Sentiment --> Dots["Interactive dots<br/>parlay-accurate color (NEW)"]
  Sentiment --> Feed["Play list<br/>parlay-accurate color (NEW)"]
  Summary --> Popover["Hover / tap popover<br/>what happened + parlay impact (NEW)"]
  Dots --> Popover
```

**How it works at a high level:**

- **Parlay-accurate sentiment:** Each leg matcher knows the leg's market, backed team or player, and direction (`OVER`
  vs `UNDER`, or `ANYTIME_TD`). A scoring play by the backed team helps a spread or moneyline leg and hurts the
  opponent's; a scoring play helps a game or team total `OVER` and hurts an `UNDER`; turnovers invert that polarity;
  positive player stat plays help that player's `OVER` or touchdown legs and hurt `UNDER` legs (while negative-yardage
  or turnover plays invert). When one play touches multiple legs on the same slip, unanimous positive impact is green,
  unanimous negative impact is red, conflicting impact is amber/mixed, and ambiguous plays stay neutral.
- **Hover and tap popovers:** Timeline dots become focusable buttons with generous touch hit targets so phone users can
  tap a dot without zooming. Hovering on desktop or tapping on mobile opens a lightweight popover anchored to the dot
  (clamped inside the card viewport) showing the clock, team, full play description, and one concise impact line per
  affected leg (such as "Helps BUF -3.5" or "+18 yds · Josh Allen Over 245.5 Pass Yds"). Tapping outside or pressing
  Escape closes it, and HTMX live swaps keep the markup clean without broken state.

**Why this beats the alternatives:**

- *Versus native HTML `title` attributes:* Native tooltips cannot render structured multi-line leg impacts, have a slow
  hover delay on desktop, and do not work at all on touchscreens.
- *Versus re-simulating win probability on every play:* ESPN's play feed does not include full running box-score
  snapshots for every player stat at every timestamp, so directional per-leg impact is accurate, fast, deterministic,
  and easy to read at a glance.
- **Complexity (`medium`):** Evaluating directional impact across spreads, moneylines, game and team totals, and player
  props (including Over/Under polarity and multi-leg conflicts on the same play) while pairing it with a phone-first
  hover/tap popover spans play-matching logic, view building, templates, and client interaction without adding new data
  sources.
- **Risk (`medium`):** A wrong polarity rule or misaligned popover can confuse live sweat without risking data loss or
  paid-API spend; deterministic Go unit tests cover the impact rules across markets, while hover/tap positioning and
  touch dismissal rely on DOM behavior that backend tests only partially exercise.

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
