---
slug: slip-modes-versus
status: implementing
created: "2026-12-21"
summary: Add video-game slip modes (auto-styled Single-Player, Co-Op, and competitive Versus) with creator-chosen leg and hit-chance rules, simultaneous kickoff reveals, House-anchored podium rankings, and a Versus Record Book tab.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-22T01:41:43Z"
area: slips
complexity: high
risk: high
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
