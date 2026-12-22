---
id: adr-slip-modes-versus
title: Slip modes and Versus parlays
type: decision
summary: Add video-game slip modes (auto-styled Single-Player, Co-Op, and competitive Versus) with creator-chosen leg and hit-chance rules, simultaneous kickoff reveals, House-anchored podium rankings, and a Versus Record Book tab.
area: slips
touched:
    - GLOSSARY.md
    - internal/board
    - internal/db
    - internal/db/migrations
    - internal/push
    - internal/record
    - internal/refresh
    - internal/replay
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - glossary
    - groups
    - record-book
    - routes
    - schema
    - slips
closed: "2026-12-22"
---

# Slip modes and Versus parlays

## Context

Today every slip in Sunday Parlay Club behaves the same way: one shared parlay where every member adds legs and the
whole group wins or loses together. A solo user in their "Just me" group still sees shared-slip framing, and friends in
a club have no way to play head-to-head parlays against each other without splitting into solo groups and comparing
screenshots by hand.

```mermaid
flowchart LR
  Group["Any group (solo or friends)"] --> Slip["Shared slip (one mode)"]
  Slip --> Ticket["One combined parlay<br/>all legs visible immediately"]
  Ticket --> Record["Record Book: Parlays | Pick-Em"]
```

When friends want a weekly parlay competition, they need hidden picks before kickoff so nobody copies, fair shared
constraints so nobody stuffs heavy favorites to cheese a win, and a standings board that stays fun even on the many
Sundays when nobody cashes a full ticket.

## Goals and non-goals

**Why now:** The app already has the pick board, Hit chance math, live progress probabilities, sportsbook export,
recurring schedules, and multi-mode Record Book tabs. Extending slips with modes unlocks competitive group play without
adding paid API spend or a second betting flow.

**Goals:**

- Style slips around three game modes strictly on slips: automatic **Single-Player** presentation for 1-person groups or
  1-member slips, explicit **Co-Op** presentation for shared multi-member slips, and a new **Versus** mode selectable
  when creating one-off or recurring group slips.
- Let a Versus slip creator configure shared match rules: exact legs per player plus a hit-chance constraint (open,
  per-leg % range, or whole-ticket % range), with quick presets for fast phone setup. Enforce these rules at pick time
  against Hit chance so pre-kickoff line drift never invalidates a picked leg.
- Hide opponents' picks in a pre-kickoff lobby (showing only readiness and leg counts) until the slate's first kickoff,
  when every complete, rule-valid ticket auto-locks and all picks reveal at once. Players who do not finish before
  kickoff sit out that round instead of stalling the match.
- Rank every Versus slip with **The House** always on the leaderboard: winning tickets finish above The House ordered by
  highest combined odds; The House sits immediately below winning tickets (taking 1st whenever everyone busts); busted
  tickets place below The House ordered by most legs hit, breaking ties by longer combined odds across hit legs.
- Reuse each player's own ticket flow on Versus slips—pick board (highlighting legal picks), analyzer review, personal
  DraftKings/FanDuel export, personal wager logging, and live hit-chance tracking—topped by a live Versus leaderboard
  after reveal.
- Add a **Versus** tab to the Record Book, isolated from Co-Op totals and Pick-Em, showing wins, Beat-the-House rate,
  podiums, cashed tickets, flat-unit P/L, and per-member Versus slip history.

**Non-goals:**

- Folding Pick-Em into slip modes (modes apply strictly to slips; Pick-Em stays its own tab).
- Offering an explicit Single-Player mode selector inside multi-person group slip creation (Single-Player is automatic
  styling for 1-person groups and 1-member slips only).
- Blocking picks on analyzer Price tags, Parlay grades, or Red/Yellow/Green construction warnings (the analyzer stays
  funny and advisory; only creator-configured Versus match rules gate entry validity).
- Adding money handling, buy-ins, side pots, or any new paid odds or prop API calls.

## Decision

Add a per-slip mode distinguishing **Co-Op** (shared ticket) and **Versus** (independent player entries under shared
rules, hidden until slate kickoff and ranked against **The House**), while auto-styling 1-person groups and 1-member
slips as **Single-Player** and isolating Versus standings in the Record Book.

### Before

```mermaid
flowchart TD
  Create["New slip / schedule"] --> Shared["Shared slip only"]
  Shared --> Open["All legs visible<br/>one ticket for group"]
  Open --> Live["Single-ticket Live view"]
  Live --> RB["Record Book: Parlays | Pick-Em"]
```

### After

```mermaid
flowchart TD
  Create["New slip / schedule"] -->|"1-member / solo group"| Solo["Single-Player styling<br/>(auto)"]
  Create -->|"Co-Op (default)"| Coop["Co-Op slip<br/>one shared ticket"]
  Create -->|"Versus (NEW)"| Lobby["Versus lobby (NEW)<br/>hidden opponent picks + rules"]
  Lobby -->|"First kickoff: auto-lock"| Reveal["Simultaneous reveal (NEW)<br/>live leaderboard + expandable tickets"]
  Reveal --> Podium["Final standings (NEW)<br/>Cashers -> The House -> Legs hit (odds tiebreak)"]
  Coop --> RB["Record Book: Co-Op | Versus (NEW) | Pick-Em"]
  Solo --> RB
  Podium --> RB
```

**Why this beats the alternatives:**

- *Per-slip mode vs. per-group mode:* Friends in one club want to play both their weekly Co-Op parlay and a Versus match
  in the same group without splitting members or duplicating groups.
- *One big reveal at slate start vs. per-game reveal:* Revealing every ticket together at the slate's first kickoff
  eliminates late-window peeking or copycat adjustments and creates one clean "cards on the table" moment.
- *The House always on the board vs. House only when all bust:* Keeping The House permanently between cashers and busted
  entries makes every round immediately legible—beating The House means you cashed, while busted players still race for
  the top spot behind it.
- *Building Versus on slips vs. a separate top-level system like Pick-Em:* Reusing slips, recurring schedules, slate
  scopes, the pick board, highlights, live progress, export, and wagers avoids duplicating the entire betting stack.
- **Complexity (`high`):** Coordinating a new per-player ticket lifecycle inside slips—enforcing pre-reveal privacy
  across every slip, board, SSE, notification, and share surface, checking pick-time hit-chance constraints,
  auto-locking at kickoff, and scoring House-anchored leaderboards across live and Record Book views—spans many packages
  and subtle state invariants.
- **Risk (`high`):** Touches persistent slip and schedule tables, every Co-Op slip workflow, auto-grading, and
  pre-kickoff visibility boundaries where a leak spoils hidden picks or a regression disrupts active Co-Op slips, while
  multi-player phone UI flows are only partially covered by automated tests.

## Overview

### Before

```mermaid
flowchart TD
  Create["New slip or schedule"] --> Shared["Shared slip only"]
  Shared --> Open["All legs visible on one group ticket"]
  Open --> Live["Single-ticket Live view"]
  Live --> RB["Record Book: Parlays | Pick-Em"]
```

### After

```mermaid
flowchart TD
  Create["New slip or schedule"] -->|"Solo group or 1 member"| Solo["Single-Player framing (auto)"]
  Create -->|"Co-Op (default)"| Coop["Co-Op slip: one shared ticket"]
  Create -->|"Versus"| Lobby["Versus lobby: hidden opponent picks and Hit chance rules"]
  Lobby -->|"First kickoff: auto-lock"| Reveal["Simultaneous reveal: House-anchored leaderboard and expandable tickets"]
  Reveal --> Podium["Final standings: Cashers, The House, then busted by legs hit"]
  Coop --> RB["Record Book: Co-Op | Versus | Pick-Em"]
  Solo --> RB
  Podium --> RB
```

## Consequences

- **Easier:** Running weekly or one-off head-to-head parlay matches inside an existing friend group without splitting into solo groups or comparing screenshots, reusing the pick board, analyzer, personal sportsbook export, wager logging, and live tracking.
- **Easier:** Solo play feels native with no extra configuration because 1-person groups and 1-member Co-Op slips automatically wear Single-Player framing and drop multi-member waiting chrome.
- **Easier:** Keeping matches fair and fun even when nobody cashes: pick-time Hit chance bounds (`pick_hit_pct`) protect legal picks from pre-kickoff line drift, and keeping **The House** permanently on the board turns busted rounds into a race for the top spot behind it.
- **Harder:** Every new slip read surface (templates, pick board signals and highlights, activity feed, export, public share, push notifications, and live snapshots) must enforce the pre-reveal privacy boundary or risk leaking hidden picks before kickoff.
- **Harder:** Record Book and replay queries now split on `mode = 'coop'` vs. `mode = 'versus'`; any new aggregate query that omits the mode filter will contaminate Co-Op or Versus stats.
- **Harder:** Shared slip services, grading, `NextStep`, and line-move sync now carry two lifecycles (shared ticket vs. independent per-member entries, early-bust grading vs. wait-for-all-entered-legs grading, and slip-wide vs. per-member placement).
- **Revisit:** Defaulting the pick board's `"Hide ineligible"` filter (`?eligible=1`) to off on server render rather than on at phone width.
- **Revisit:** Showing the `Versus` tab in `/record` for 1-person groups that have no Versus history.
- **Revisit:** Automated browser coverage for the multi-player phone UI flows (preset chips, Ready toggle, and expandable post-reveal tickets), which today rely on Go unit and handler tests.

## Alternatives considered

- **Per-group mode instead of per-slip mode.** Rejected because friends in one club want to play both their weekly Co-Op parlay and a Versus match without splitting members or duplicating groups.
- **Staggered per-game reveals instead of one reveal at slate kickoff.** Rejected because revealing legs game by game lets players peek at early picks and copy or hedge late-window legs; one reveal at first kickoff creates a clean "cards on the table" moment.
- **Showing The House only when everyone busts.** Rejected because placing The House permanently between cashers and busted entries makes every leaderboard immediately legible—beating The House always means you cashed, while busted players still compete behind it.
- **A separate top-level system outside slips (like Pick-Em).** Rejected because it would duplicate recurring schedules, slate scopes, the pick board, highlights, live progress, sportsbook export, and wager tracking.
- **An explicit Single-Player mode option for multi-person groups.** Rejected because Single-Player has no distinct rules; deriving it automatically for 1-person groups and 1-member Co-Op slips avoids a third persisted mode.
- **Blocking picks on analyzer Price tags, Parlay grades, or linter warnings.** Rejected to preserve the funny, advisory analyzer; only creator-configured Versus match rules gate entry validity.
- **Re-evaluating Hit chance rules against live odds at kickoff.** Rejected because pre-kickoff line movement would silently invalidate picks a player already made; storing `pick_hit_pct` at pick time keeps legal picks valid.

## Implementation notes

- **Create-slip form field name:** Because `/slips/new` already uses `mode` for `one_off` vs. `recurring`, `POST /slips` reads `slip_mode` (`coop` or `versus`) so existing `/slips/new?mode=recurring` links keep working. Schedule endpoints accept `mode` directly.
- **`"Hide ineligible"` defaults off on server render:** The design suggested enabling it by default on phones, but the pick board leaves `?eligible=1` off initially so zero-JS visitors see muted `Outside rules` options and can opt in via the toggle chip.
- **Single-Player member-count header:** Hiding `· N members` on slip headers checks `MemberCount > 1` rather than `not IsSinglePlayer` so multi-member slips always display their count while real 1-member slips stay uncluttered.
- **Post-reveal export guard for DNS and non-members:** Exporting a revealed Versus slip still requires a valid complete entry for the viewer, preventing DNS members and non-members from getting an unlocked export card. Live revealed slips render `#slip-export` only once inside the secondary live area.
- **Lazy kickoff auto-lock:** Auto-lock runs idempotently on slip load, live refresh, and auto-grade instead of on a new scheduled job. Because SQLite can still hold `OPEN` right after kickoff until one of those paths runs, every visibility and mutation guard checks the reveal clock directly rather than trusting `status` alone.
- **Zero-entry Versus slips remain `OPEN`:** When nobody completes a valid ticket before first kickoff, auto-lock leaves the slip `OPEN` and `NextStep` reports `closed` rather than locking or grading an empty match.
- **Unpriced manual picks under Hit chance rules:** When a Versus slip sets a `per_leg` or `ticket` rule, unpriced `OTHER` picks (`odds == 0`) are rejected so players cannot bypass the bound.
- **Live snapshots and line sync:** Live snapshots skip unrevealed Versus slips and omit the shared slip-level probability series post-reveal (recording per-leg snapshots only). Line-move sync checks `placed_at` per member on Versus slips and preserves each leg's stored `pick_hit_pct`.
- **Encrypted push payloads:** Because Web Push payloads are encrypted in transit, tests assert the Versus graded notification copy directly on the message builder.

## Follow-ups

- **Phone default or persistence for `"Hide ineligible"`:** Decide whether mobile pick-board visits on `per_leg` Versus slips should default `?eligible=1` on (or remember the user's toggle) while keeping muted `Outside rules` options one tap away.
- **Browser tests for Versus phone flows:** Add automated phone-width browser tests covering the `/slips/new` Versus preset picker, pre-reveal lobby Ready toggle, kickoff reveal transition, and expandable post-reveal player tickets.
- **Hide empty `Versus` Record Book tab for solo groups:** Omit the `Versus` tab on `/record` when a 1-person group has no historical Versus slips so solo players do not see an empty competitive tab.
