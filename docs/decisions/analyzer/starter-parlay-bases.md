---
id: adr-starter-parlay-bases
title: Starter parlay bases by style
type: decision
summary: Replace generic Cleanest builds combos with a compact shelf of priced-first starter parlay styles across empty slips and the Slip Builder.
area: analyzer
touched:
    - GLOSSARY.md
    - internal/analyzer
    - internal/board
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - glossary
    - routes
    - slips
closed: "2026-12-29"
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

## Overview

Cleanest builds are now a cached shelf of named starter parlay styles, surfaced at the top of every empty-slip entry point: the open slip hub, the empty pick-board slate, empty single-game detail, and the Build screen.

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
  Cache["board.Loader in-memory starter base cache<br/>(OddsVersion + earliest kickoff)"]
  Rules["Co-Op slots / Versus bounds / Boost goal"]
  Build["Build screen (empty target)"] --> Shelf["Starter Bases shelf (up to 4 styles)"]
  Hub["Empty open slip"] --> Shelf
  PickSlate["Empty pick-board slate"] --> Shelf
  GameDetail["Empty game detail"] --> GameShelf["Single-game styles (up to 2)"]
  Cache --> Shelf
  Cache --> GameShelf
  Rules -.->|"bypass cache, constrain on demand"| Engine["board.BuildStarterBases<br/>(single GradeLeg pass, 5 style builders, 50% overlap dedupe)"]
  Engine --> Shelf
  Engine --> GameShelf
  Shelf -->|"batch add"| Batch["POST /slips/{id}/legs/batch<br/>POST /slips/draft/legs/batch"]
  GameShelf -->|"batch add"| Batch
  Batch --> Tweak["Tray / pick board to swap or remove"]
```

## Consequences

- **Easier:** Starting an empty ticket now takes one tap to a named, well-priced parlay base with its own natural 2–3 leg size, on all four entry points including the Build screen and empty pick-board slate.
- **Easier:** Solo players with no slip yet can start from a base through `POST /slips/draft/legs/batch`, which lazily creates or reuses their Draft slip.
- **Easier:** Starter shelves respect Co-Op open slots, teammate visible legs, Versus per-leg and whole-ticket Hit chance rules, and Boost goals through one shared `starterOptionsForSlip` helper, so those constraints stay consistent across surfaces.
- **Harder:** Empty-slip behavior now has several branches (plain empty shelf, legacy risk/legs query path, one-slot single-leg fallback, full-slate Boost fallback, no-qualifying-base game-detail fallback, Build shelf gated on the Pick step) that future changes must keep in sync across templates, handlers, and docs.
- **Revisit:** Keeping the legacy `SelectHighlights`/Auto-Finish paths alongside Starter Bases leaves two suggestion systems to maintain; once risk/legs query links and Boost full-slate cases are migrated, the legacy paths may be removable.

## Alternatives considered

- **Keeping the Safe / Balanced / Longshot toggle and 2–6 leg bar as the only suggestion UI.** Rejected because generic risk toggles lack a football identity, invite bloated tickets, and never reached the Build screen or empty pick-board slate.
- **Running `OptimizeParlays` once per style.** Rejected because five branch-and-bound searches waste CPU and still produce undifferentiated combos; a single pre-scored pass feeding five small bounded template builders is cheaper and yields distinct, named styles.
- **Persisting suggested parlays in SQLite on a schedule.** Rejected because suggestions derive deterministically from cached odds in milliseconds; persistence would add schema, migration, and stale-line cleanup for no gain.
- **Allowing a shelf to widen to `Rip Off` legs to fill four slots.** Rejected because thin or single-game slates should omit a style rather than lower the pricing bar; surfaces hide cleanly when no base qualifies.

## Implementation notes

- `board.Loader.LoadStarterBases` takes already-loaded rows and games (`StarterRequest`) rather than reloading the week or game board, so callers avoid duplicate signal loading; constrained requests build directly instead of reading or writing the cache.
- The starter cache key includes normalized `LockedGameID`, `maxLegs`, and `maxBases` in addition to week, scope, home book, and same-game flag. Requests carrying viewer-picked rows bypass the cache, and `earliestKickoff` only considers future scoped games so already-started games do not force permanent misses.
- `board.StarterBase.CombinedChance` carries ticket-wide Hit chance over existing visible `SlipLegs` plus new legs; shelf cards use it so Hit chance matches combined odds, grade, and SGP notes when teammate legs exist.
- Explicit `risk` or `legs` query parameters on an empty slip hub, game detail, or Build slip still route to the legacy highlights or Auto-Finish path, keeping the slump-nudge link and existing risk-query behavior working.
- An empty slip with one open slot falls back to clean single-leg highlights rather than rendered parlay cards, and a game detail whose Boost goal needs the full slate defers to the legacy highlights strip. A game detail with no qualifying starter base also falls back to the legacy strip.
- The Build screen shelf is gated on `activeSlip.Next.Step == slips.StepPick`, so editable slips past pick never show "Load base" buttons that would fail.
- `TestBuildStarterBasesLatencyBudget` once exceeded its budget under a fully parallel `go test -short ./...` run while passing in isolation; treat it as sensitive to machine load.

## Follow-ups

- **Retire or narrow the legacy empty-slip Auto-Finish and Cleanest-builds paths.** Once the `risk`/`legs` query links and slump-nudge "Try Safe highlights" button can target Starter Bases, remove the duplicate suggestion surfaces on empty slips, game detail (including the full-slate Boost and no-qualifying-base fallbacks), and the Build screen.
- **Stabilize the starter-bases latency budget test.** `TestBuildStarterBasesLatencyBudget` once measured 16.8 ms under a full parallel test run while passing in isolation; either raise the budget, serialize the test, or measure the engine directly so CI load does not cause flakes.
