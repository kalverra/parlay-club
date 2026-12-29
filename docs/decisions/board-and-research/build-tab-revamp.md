---
id: adr-build-tab-revamp
title: Revamp Research into the Build Slip Builder
type: decision
summary: Turn the Research tab into a visual, slip-aware Build workspace with Best Fits, Game Scripts, and Explore views, strict +EV highlighting, and clickable layman's explainers for betting and stat terms.
area: board-and-research
touched:
    - AGENTS.md
    - GLOSSARY.md
    - cmd/server
    - internal/analyzer
    - internal/research
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - docs-hub
    - glossary
    - routes
    - slips
closed: "2026-12-29"
---

# Revamp Research into the Build Slip Builder

## Context

Today the Research tab opens with a search box, two dropdowns, three rows of filter chips, and a flat list of bet cards.
A member who opens the tab to find good picks has to know which player or game to search for before the screen helps
them, and has to tap into each bet to see whether the price or stats actually back the play.

At the same time, SQLite already caches almost everything needed to surface high-signal plays proactively: sharp-book
and multi-book fair odds, two-way hold, key-number hooks, five-game logs, `nflverse` expected opportunity and EPA
matchups, vacated usage from injured teammates, weather, and the parlay optimizer. None of that drives the landing
experience, and building a new slip from Research requires hopping between separate flows instead of assembling and
grading legs in one place.

Finally, the project's glossary and copy rules currently ban `+EV` and `edge` language. That hides a useful distinction:
when a sportsbook genuinely beats the de-vigged fair market line, members should see it clearly—and any unfamiliar
betting or stat term should explain itself in plain language on tap.

## Goals and non-goals

**Why now:** All underlying odds, sharp-reference, game-log, weather, injury, and `nflverse` feeds are already cached in
SQLite, and Draft slips plus the parlay optimizer already exist. Revamping the tab turns existing data into a real
pick-finding and slip-building tool with zero extra external API credits.

**Goals:**

- Rename the **Research** navigation tab to **Build** (titled **Slip Builder**), keeping existing `/research` links and
  deep-dive sheets working seamlessly.
- Make the screen slip-aware from the first load: bind to an open club slip or seamlessly start/reuse a solo
  **Draft slip** when no open slip is selected, with a sticky slip dock on phones and a live right-hand workbench on
  wide screens.
- Provide a dynamic view switcher inside the Slip Builder shell:
  - **Best Fits** (default): ranks plays for the active slip (cross-game first) with an auto-finish strip and visual
    proof cards (price spectrum, recent form vs. line, expected-vs-actual opportunity, matchup EPA, and live slip-impact
    preview).
  - **Game Scripts**: groups the slate by deterministic game environments (shootout, wind under, clock drain, vacated
    usage), leading with the top single leg per game so members build clean cross-game parlays without paying the SGP
    tax, while tucking optional same-game stacks behind a clear SGP-tax disclaimer.
  - **Explore**: preserves full search, game/player dropdowns, and market filters with the same live slip-impact cues.
- Define and surface **`+EV`** strictly and narrowly: show a `+EV` badge only when a leg's offered payout strictly beats
  its de-vigged **Fair reference** (above 0% expected value). When markets are tight and no true `+EV` exists, surface
  low-vig / best-priced lines and statistical backing honestly without faking an edge.
- Lift the hard ban on `+EV` and `edge` terms in the glossary and docs, and make non-typical betting and stat terms
  (`+EV`, `Vig`, `Fair Odds`, `Implied %`, `Key Number`, `SGP Tax`, `xYds`, `EPA`, `WOPR`, `CPOE`) clickable inline
  pop-ups with layman's explanations linked to the Docs glossary.

**Non-goals:**

- Adding new external APIs, paid stat feeds, or LLM-generated pick prose.
- Redesigning the Tier 2 deep-dive player or bet sheets (covered separately by `research-visuals-and-trends`) or the
  existing Pick Board screens.
- Auto-promoting same-game parlays as the primary recommendation path.
- Changing how `Price tag` or `Parlay grade` points are scored.

## Decision

### Before

```mermaid
flowchart LR
  TAB["Research tab"] --> SEARCH["Search + dropdowns + filter chips"]
  SEARCH --> FLAT["Flat text bet cards"]
  FLAT -->|"tap each card"| DETAIL["Bet / Player sheet"]
  FLAT -->|"modal add"| SLIP["Separate slip screen"]
```

### After

```mermaid
flowchart LR
  TAB["Build tab (Slip Builder)"] --> SHELL["Target slip or auto Draft + live dock/workbench"]
  SHELL --> SWITCH["View switcher"]
  SWITCH --> FITS["Best Fits<br/>(strict +EV, low-vig, stats, auto-finish)"]
  SWITCH --> SCRIPTS["Game Scripts<br/>(1 top leg/game, optional SGP w/ tax note)"]
  SWITCH --> EXPLORE["Explore<br/>(search + filters + slip impact)"]
  FITS --> CARDS["Visual proof cards + inline term pop-ups"]
  SCRIPTS --> CARDS
  EXPLORE --> CARDS
  CARDS -->|"1-tap add / remove"| SHELL
```

We will replace the search-first Research landing page with a unified **Build** (Slip Builder) workspace that wraps
three switchable views—**Best Fits**, **Game Scripts**, and **Explore**—around a persistent target slip (auto-creating a
Draft slip when needed) and renders visual proof cards with strict `+EV` cues and clickable layman's term pop-ups.

Keeping Research as a standalone read-only search screen was rejected because members still had to bounce between
Research and the pick board to see how a leg affects their Parlay grade, conflicts, or pacing. Making Game Scripts the
only view was rejected because pushing multi-leg same-game narratives conflicts with the SGP tax insight; leading each
script with one clean cross-game leg and gating SGP stacks behind a disclaimer preserves the narrative intuition without
hurting ticket value. Relaxing `+EV` into a loose "good vibes" badge was rejected because a strict fair-reference
threshold keeps the signal trustworthy when it appears.

This change amends `glossary` to lift the `_Avoid:_` ban on `+EV` and `edge` under **Price tag** and add clear layman's
definitions for `+EV` and related betting/stat terms surfaced by the inline pop-ups.

`complexity` is `medium` because the work coordinates new deterministic signals, strict `+EV` calculation, game-script
classification, Draft-slip workbench wiring, and phone-first/desktop templates across analyzer, board, research, and web
packages while preserving Versus privacy and engagement-tracking invariants. `risk` is `medium` because the change
reshapes the primary discovery tab, bottom navigation, and inline slip mutations, where server-side behavior is well
tested by Go handler suites but phone/desktop layout and pop-up ergonomics need careful verification.

## Overview

### Before

```mermaid
flowchart LR
  TAB["Research tab (/research)"] --> SEARCH["Search + dropdowns + filter chips"]
  SEARCH --> FLAT["Flat bet cards"]
  FLAT -->|"tap each card"| DETAIL["Bet / Player sheet"]
  FLAT -->|"modal add"| SLIP["Separate slip screen"]
```

### After

```mermaid
flowchart LR
  TAB["Build tab (/build, /research alias)"] --> SHELL["Draft-first #build-workbench<br/>(phone dock / desktop column)"]
  SHELL --> SWITCH["HTMX view switcher"]
  SWITCH --> FITS["Best Fits (default)<br/>(strict +EV, Auto-Finish, visual proofs)"]
  SWITCH --> SCRIPTS["Game Scripts<br/>(1 top leg/game, collapsed SGP stack)"]
  SWITCH --> EXPLORE["Explore<br/>(search + filters + slip impact)"]
  FITS --> CARDS["Proof cards + shared term-tip legend"]
  SCRIPTS --> CARDS
  EXPLORE --> CARDS
  CARDS -->|"1-tap add / batch / remove<br/>(OOB #build-workbench)"| SHELL
```

## Consequences

- **Easier:** Members discover picks, check live Parlay grade/pacing/conflict deltas, and assemble a solo Draft or club slip in one screen instead of hopping between Research, modals, and the pick board.
- **Easier:** Strict `+EV` badges (`>= 0.5%` on `sharp`, `consensus`, or `two_way` `FairRef` sources) and glossary-backed `term-tip` pop-ups explain value and stat terms in plain language without drifting from `/docs/glossary`.
- **Harder:** Keeping `/build` and `/research` fast and under the 150 KB HTML cap requires bounding `analyzer.ReviewSlip` calls (prefiltered pools in `Best Fits`, `Game Scripts`, and `Explore`) and keeping `term-tip` pop-ups in a shared legend strip instead of repeating them on every card.
- **Harder:** Target-slip resolution must route every read through `slips.LoadView` / `slips.LoadViews` and normalize stale `?slip_id=` parameters across tabs and `Hx-Push-Url` to preserve Versus privacy and avoid broken links.
- **Revisit:** Revisit the `0.5%` `+EV` floor and the shared `term-tip` legend placement if real use shows tight markets hide useful small edges or phone readers want pop-ups directly inside each card.

## Alternatives considered

- **Keep Research as a standalone search-first screen:** Rejected because members still had to bounce to the pick board to see how a leg affects grade, pacing, or conflicts.
- **Client-side JS framework for the workbench:** Rejected in favor of HTMX OOB `#build-workbench` swaps and server-rendered HTML/CSS, matching the rest of the app and avoiding duplicated analyzer logic.
- **Show `+EV` on one-way ATD estimates (`FairSourceOneWayEst`) or relax it into a loose badge:** Rejected because an assumed static hold would produce misleading `+EV` badges and hurt trust.
- **Lead Game Scripts with same-game parlay stacks:** Rejected because books tax correlated SGP payouts; each script leads with one clean cross-game leg and tucks any Green-lint SGP pair behind a collapsed disclaimer.
- **Add a duplicate `key-number` slug or repeat `term-tip` pop-ups on every card:** Rejected to avoid duplicate `/docs/glossary` entries and keep phone HTML payloads well under 150 KB.

## Implementation notes

- `analyzer.ComputeEV` adds a `1e-9` float boundary slack (`evBoundarySlack`) so exact boundaries like `0.50` fair probability at `+101` evaluate as `Positive: true` instead of failing on IEEE 754 rounding.
- Reused the existing `key-numbers` (plural) glossary slug and existing `add-leg` / `add-all-legs` `data-track` names so `/docs/glossary` stays duplicate-free and `TestTemplatesMarkEveryButtonAndSavingControl` does not fail on unused allowlist entries.
- Full open slips remain visible and selected in `#build-slip-select` with Slip Impact previews, while disabling `+ Add` (`AddPostURL` gated on `slips.StepPick`).
- All Build add and batch forms preserve `is_alt` consistently with Explore, and `Best Fits` / `Game Scripts` score and sort candidates before bounding `analyzer.ReviewSlip` evaluations.
- Limits: `/build` and `/research` read only cached SQLite feeds (early-week slates degrade to game lines and available signals with a "Load props" prompt), `Best Fits` caps default output at `15` cards, and `Explore` enriches up to `30` cards with Slip Impact deltas.

## Follow-ups

- Do a manual phone-width (375 px) and wide-desktop pass on the sticky bottom dock, slide-up tray, and `<details>` `term-tip` pop-ups on mobile Safari to verify there is no double-tap or scroll-trap friction.
- Add a "Show more" control to **Best Fits** if slates with more than 15 strong candidates feel truncated in practice.
