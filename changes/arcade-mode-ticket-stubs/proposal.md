---
slug: arcade-mode-ticket-stubs
status: implementing
created: "2026-12-24"
summary: Style Single-Player, Co-Op, and Versus as distinct arcade mode emblems and match headers, paired with a reusable perforated ticket-stub card treatment across Home, slip creation, active slips, history, and Live.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:00:26Z"
area: ui-and-notifications
complexity: medium
risk: medium
---

# Arcade mode stylization and perforated ticket stubs

## Context

Every screen in Sunday Parlay Club currently renders `Single-Player`, `Co-Op`, and `Versus` as small inline text pills
next to slate and week metadata. `Single-Player` and `Co-Op` even share the exact same muted gray pill style, while
`Versus` borrows the generic accent tint.

As a result, players scanning their Home group list, active slips, Live feed, or past slip history cannot tell at a
glance what kind of game they are opening or reviewing. On the Home screen, a solo group sits in the same flat list as
multi-person groups with no separation between Single-Player and Multiplayer. On the slip creation form, choosing
between `Co-Op` and `Versus` is a plain two-button toggle that undersells how different the two modes feel.

Meanwhile, the app already has a physical betting-slip personality in its Paper & Turf theme, including a notched
divider on open slips, but that ticket-stub motif is barely used elsewhere.

## Goals and non-goals

**Why now:** With `Single-Player`, `Co-Op`, and `Versus` all live across weekly slips, Live, and the Record Book, mode
identity is a primary navigation cue on every visit.

**Goals:**

- Give each Slip mode a dedicated, theme-aware visual identity across all three site themes (Paper & Turf, RedZone, and
  90s Almanac): steel-blue `1P` for `Single-Player`, turf-emerald `CO-OP` (`CO` in compact logs) for `Co-Op`, and
  crimson-ember `VS` for `Versus`.
- Redesign the Home group picker into an arcade-style mode select: a highlighted `1P SINGLE PLAYER` card for any solo
  group, followed by a `MULTIPLAYER · YOUR GROUPS` list of perforated ticket-stub cards showing each group's active
  mode, player count (`4P`, `6P`), and status.
- Replace the slip-creation mode toggle with side-by-side arcade mode-select tiles (`CO-OP` vs `VERSUS`) featuring clear
  icons, short flavor copy, and mini player-flow diagrams.
- Elevate active slips, Live cards, and slip headers with mode-colored left rails or full-width arcade match banners
  instead of blending mode into metadata pills.
- Upgrade Recent Slips and Record Book history lists into a scannable arcade match log with a fixed-width left mode
  emblem column (`VS`, `CO`, `1P`) and crisp mode-aware outcome stamps (`1ST / 6`, `WON`, `LOST`, `HOUSE`).
- Introduce a reusable perforated ticket-stub card pattern (dashed perforation seam with circular edge notches) and
  apply it thoughtfully where ticket-like items appear (group lobby stubs, active/spotlight slips, and graded ticket
  rows) while keeping phone-width readability tight.

**Non-goals:**

- Changing how `Slip mode` is stored in SQLite (`Single-Player` stays derived from group and slip membership, never
  persisted).
- Adding new gameplay modes, changing Versus or Co-Op rules, or altering analyzer grading math.
- Adding new live streams, scheduled jobs, or external API calls.
- Rewriting the pick board or player research charts.

## Decision

We will adopt an **Arcade Mode Select + Perforated Ticket Stub** design language across the app, giving `Single-Player`,
`Co-Op`, and `Versus` dedicated semantic CSS tokens, consistent compact emblems (`1P`, `CO-OP`/`CO`, `VS`), mode-framed
headers, and a reusable ticket-stub card component.

### Before

```mermaid
flowchart TD
  TOKENS["Generic accent & muted tokens"] --> PILLS["Inline mode pills<br/>(blended with slate/week tags)"]
  HOME["Flat group list<br/>(solo & groups mixed)"] --> WEEK["Group overview<br/>(uniform cards)"]
  TOGGLE["Plain 2-button mode toggle"] --> CREATE["Create slip form"]
  PILLS --> LIVE["Live feed<br/>(inline badge per card)"]
  PILLS --> HIST["Recent slips & Record Book<br/>(no mode column)"]
```

### After

```mermaid
flowchart TD
  MTOKENS["Mode tokens<br/>(1P blue · CO-OP green · VS red)"] --> EMBLEMS["Arcade emblems & banners"]
  STUB["Perforated ticket-stub<br/>CSS component"] --> HOME2["Arcade Home select<br/>(1P hero + group stubs)"]
  MTOKENS --> TILES["Mode Select tiles<br/>(CO-OP vs VERSUS)"]
  EMBLEMS --> ACTIVE["Active slips & Live<br/>(rails & match banners)"]
  EMBLEMS --> LOG["Match-log history<br/>(emblem column + stamps)"]
  STUB --> ACTIVE
  STUB --> LOG
```

This direction beats two obvious alternatives:

- **Richer inline badges only** would leave Home, Create, and Live structurally identical across modes and keep mode
  competing with slate tags.
- **Full HUD layout divergence per mode** (custom progress layouts and bespoke widgets per mode on every surface) adds
  heavy template complexity and risks breaking phone-width density across three themes.

The arcade emblem and ticket-stub system gives immediate game-menu energy with a small, reusable set of CSS primitives
and view-model fields.

**Complexity (`medium`):** The work coordinates semantic tokens across three themes, adds mode and member-count summary
enrichment on the Home landing handler, and updates templates across Home, Create, Group Overview, Slip, Live, and
Record Book without breaking existing HTMX swaps or tests.

**Risk (`medium`):** Changes touch high-traffic templates and shared CSS across phone and desktop widths where layout
polish and theme contrast are only partially verified by automated HTML tests, though no persistence or scoring logic
changes.
