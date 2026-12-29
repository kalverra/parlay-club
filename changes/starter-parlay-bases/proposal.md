---
slug: starter-parlay-bases
status: implementing
created: "2026-12-29"
summary: Replace generic Cleanest builds combos with a compact shelf of priced-first starter parlay styles across empty slips and the Slip Builder.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-29T20:05:59Z"
area: analyzer
complexity: medium
risk: medium
---

# Starter parlay bases by style

## Context

Players starting a fresh Sunday ticket, a Draft, a Co-Op slot, or a Versus entry often ask for pre-suggested parlays to
load, tweak, or draw ideas from. Sportsbooks like FanDuel answer that need with themed pre-built parlays, but they pack
them with long odds and high-hold anytime touchdown scorers that drain a bettor's wallet fast.

Today our Cleanest builds strip offers generic 2- and 3-leg combos behind a Safe / Balanced / Longshot toggle and a
manual 2–6 leg bar. That setup has three problems:

- **No football identity.** Cards read like math outputs ("2-leg combo") instead of styles friends recognize and want to
  play with.
- **Missing at the starting line.** The strip sits below the ticket card on an open slip hub and inside a single game's
  detail view. A player opening the Build screen (Slip Builder) or landing on an empty pick board after starting a Draft
  sees no starter bases at all.
- **Extra controls that invite bloat.** A 2–6 leg selector nudges players toward longer tickets instead of letting each
  build sit at a sensible size, while still running an on-demand search on every toggle.

## Goals and non-goals

### Why now

Empty-slip and Draft flows are the main way casual friends start picking on Sunday morning. Giving them 3–4 well-priced,
relatable starting points right where they begin makes picking faster, teaches what good pricing looks like, and keeps
them from copying sportsbook TD traps.

### Goals

- Upgrade Cleanest builds into a **Starter Bases** shelf of up to 4 distinct, named styles built from cached
  `Good Price` (fallback `Fair Price`, never `Rip Off`) legs with zero Red conflicts:
  - **Clean Lines** (2–3 cross-game spread, total, or moneyline legs at low hold)
  - **Price Shopper** (2–3 highest-rated prices across markets, skipping high-hold TDs unless genuinely well-priced)
  - **Game-Script Stack** (2–3 correlated same-game legs built from Green linter patterns, paired with the SGP-tax note)
  - **All-Day Sweat** (3 legs paced across Early, Late, and prime-time kickoff windows when the slate spans them)
  - **Honest Longshot** (2–3 well-priced legs in the 20–45% Hit chance band for players who want a longer payout without
    6-leg bloat)
- Surface the shelf wherever a player faces an empty slip: the top of the Build screen (Slip Builder), the open slip
  hub, the empty pick-board slate, and single-game detail (scoped to single-game styles).
- Fill only the viewer's open slots on tap, then drop them into the tray or pick board so any leg is one tap from a swap
  or removal.
- Let each style pick its own natural length (2–3 legs) on unconstrained slips; restrict length and Hit chance bounds
  only when Co-Op slot limits, Versus rules, or an active Boost goal require it.
- Keep compute cheap and API spend at zero: score the slate's cached odds once, build styles with small bounded template
  passes, and memoize unconstrained slate shelves in memory keyed by odds freshness.
- Hold up to `PHILOSOPHY.md`: every card shows its Parlay grade, combined Hit chance as a percent, combined odds, and
  `$10 profits $X` preview; cards are framed as editable bases, never locks or ways to beat Vegas.

### Non-goals

- Adding new external odds API calls, background cron jobs, or persistent database tables for suggested parlays.
- Auto-filling or overwriting another member's picks in a Co-Op slip.
- Keeping the manual 2–6 leg-count selector on unconstrained slips.
- Replacing the post-pick "Best fits for this slip" single-leg strip once legs are already on the ticket.
- Introducing any AI, LLM, or predictive win-probability model; every base comes from deterministic market-price and
  linter rules.

## Decision

Upgrade Cleanest builds into a small, cached shelf of named starter parlay styles that size themselves naturally and
appear at the top of every empty-slip entry point, including the Build screen.

### Before

```mermaid
flowchart LR
  Build["Build screen (Slip Builder)"] -->|"no starter bases"| Browse["Cold board / filters"]
  Hub["Empty open slip"] --> Controls["Risk toggle + 2–6 leg bar"]
  PickSlate["Empty pick-board slate"] -->|"no starter bases"| Games["Game list"]
  Controls -->|"per-request search"| Combos["Generic 2–6 leg combos"]
  GameDetail["Game detail"] -->|"risk toggle"| GameCombos["Generic game combos"]
```

### After

```mermaid
flowchart LR
  Cache["In-memory slate base cache<br/>(single score pass + style templates)"]
  Build["Build screen (empty target)"] --> Shelf["Starter Bases shelf (up to 4 styles)"]
  Hub["Empty open slip"] --> Shelf
  PickSlate["Empty pick-board slate"] --> Shelf
  GameDetail["Game detail"] --> GameShelf["Single-game styles"]
  Cache --> Shelf
  Rules["Co-Op slots / Versus bounds / Boost goal"] -.->|"constrain on demand"| Shelf
  Shelf -->|"one-tap fill open slots"| Tweak["Pick tray / board to swap or remove"]
```

Each style uses a dedicated, tiny-pool builder over a single pre-scored pass of cached dual-book rows rather than
running a general branch-and-bound search five times. Unconstrained slate shelves cache in memory on the single instance
and invalidate when cached odds refresh or a game kicks off; constrained slips (Co-Op with partial picks, Versus with
Hit chance rules, or active Boost goals) reuse the same pre-scored rows on demand.

This beats two obvious alternatives:

- **Keeping the Safe / Balanced / Longshot + 2–6 leg optimizer as-is.** Generic risk toggles fail to give friends
  recognizable football styles, invite longer tickets, and miss the Build screen and empty pick-board slate entirely.
- **Precomputing and storing suggested parlays in SQLite on a schedule.** Persisting suggestions adds schema, migration,
  and stale-line cleanup complexity for data that already derives deterministically from cached odds in a few
  milliseconds.

**Complexity is `medium`** because the change coordinates new style builders, an odds-freshness memoization seam, and
four web surfaces while preserving Co-Op, Versus, Draft, and Boost goal contracts across packages. **Risk is `medium`**
because it alters empty-slip discovery and batch-add flows on core picking screens where template and interaction bugs
rely on integration tests rather than the compiler alone, though it touches no persistent schema, money logic, or
external APIs.
