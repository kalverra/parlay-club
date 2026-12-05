---
id: adr-leg-research-revamp
title: Remove priced-in player pills and consolidate leg research
type: decision
summary: Remove priced-in player pills and consolidate leg research
area: board-and-research
touched:
    - internal/board
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - docs-hub
    - routes
    - slips
closed: "2026-12-01"
---

# Remove priced-in player pills and consolidate leg research

## Context

Two UI habits currently mislead bettors and scatter single-leg context across the app.

1. **Player pills on the bet screen imply an edge that is not there.** The pick board and research cards tag players and
   options with pills like *Smash matchup*, *Role bump*, and *High volume*. Those facts are already baked into the
   sportsbook line. Putting them on a pick button makes a priced-in observation look like a hidden advantage, which runs
   against the club's rule against +EV hype and clutters phone screens.
2. **Leg context is split across separate pages with no glanceable middle step.** A person looking at a leg on the
   research page sees three competing links (*Research bet*, *Player sheet*, *Game sheet*) and must leave the list to
   answer the basic question: *why is this line set where it is?* Meanwhile, the pick board and research explorer still
   carry signal filter chips and pills that duplicate fragments of that story without explaining the line.

```mermaid
flowchart TD
  PB["Pick Board (Bet Screen)"]
  PILLS["Player Pills: Smash matchup, Role bump, High volume"]
  EXP["Research Explorer Cards"]
  BET["Full Bet Research Page"]
  PS["Separate Player Sheet"]
  GS["Separate Game Sheet"]

  PB -->|"clutters rows, implies edge"| PILLS
  EXP -->|"repeats pills and signal chips"| PILLS
  EXP -->|"leaves list"| BET
  EXP -->|"separate jump"| PS
  EXP -->|"separate jump"| GS
```

## Goals and non-goals

### Goals

- **Remove priced-in player pills from the bet screen and explorer.** Drop *Smash matchup*, *Role bump*, and
  *High volume* pills (and their signal filter bar) so the picking screen shows only the line, odds, Hit chance, Price
  tag, and split-line info.
- **Keep slip-construction fit separate from priced-in context.** Let the existing *Best fits for this slip* strip and
  Construction review handle how a leg pairs with an open slip, instead of mixing slip-fit badges with player pills on
  every row.
- **Consolidate single-leg context into the Research page.** Make the Research page the single home for understanding
  any individual leg, rather than splitting the story across player pills and separate player/game sheet jumps on every
  card.
- **Add a two-tier leg research flow: inline preview, then detailed view.**
  - **First tap (inline preview under the leg):** Expands under the leg to answer *"Why is this line where it is?"* at a
    glance with neutral, factual bullets (recent median/range against the line, role or injury context, opponent defense
    rank, weather/game environment, and FD vs. DK price snapshot).
  - **Second tap (detailed view):** Opens the full research view with deeper explanations, game-by-game charts, matchup
    visualizations, and full-market book comparisons.
- **Stay phone-first and zero-credit.** Both the inline preview and the detailed view read cached SQLite data only,
  spend no paid API credits, and work cleanly at phone width.

### Non-goals

- Changing analyzer math, Hit chance, Price tag rules, Parlay grade, or Construction linter logic.
- Adding new paid external APIs or changing odds/props refresh schedules.
- Changing slip locking, voting, live progress, auto-grading, or sportsbook export.
- Removing standalone game/player utilities needed for unmatched-player repair or direct fallback links from
  past/unlinked legs.

## Decision

Remove priced-in player pills from the bet screen and consolidate single-leg context into a two-tier Research flow: a
one-tap inline preview that explains why the line is set where it is, followed by an optional drill-in to the detailed
research view.

### Before

```mermaid
flowchart LR
  subgraph BetScreen["Pick Board"]
    ROW1["Leg Row + Player Pills"]
  end
  subgraph ResearchOld["Research Page"]
    CARD1["Explorer Card + Signal Chips"]
    CARD1 -->|"full page load"| BET1["Bet Research Page"]
    CARD1 -->|"separate link"| PS1["Player Sheet"]
    CARD1 -->|"separate link"| GS1["Game Sheet"]
  end
  ROW1 -->|"Research link"| BET1
```

### After

```mermaid
flowchart LR
  subgraph BetScreenNew["Pick Board (cleaned up)"]
    ROW2["Leg Row: Line, Odds, Hit chance, Price tag"]
  end
  subgraph ResearchNew["Consolidated Research Page"]
    CARD2["Leg Card (no priced-in pills)"]
    PREVIEW["Inline Preview (NEW): Why is this line where it is?"]
    DETAIL["Detailed View: Full explanations and visualizations"]
    CARD2 -->|"1st tap: opens inline"| PREVIEW
    PREVIEW -->|"2nd tap: drill in"| DETAIL
  end
  ROW2 -->|"Research link"| ResearchNew
```

### Why this approach

- **Removing priced-in pills beats renaming them.** Even softer badge labels on a pick button imply a recommendation.
  Moving role, injury, usage, and matchup facts into a neutral *"Why is this line where it is?"* preview gives bettors
  honest context without pretending the app beat the market.
- **Inline preview then detailed view beats jumping straight to a full page.** On a phone, bouncing back and forth
  between a list and full research pages slows browsing and loses scroll position. A compact inline preview answers the
  core question in place, while keeping charts and full-book tables one tap deeper so the list stays light.
- **Consolidating around the leg beats separate Bet, Player, and Game links on every card.** A bettor evaluates a
  specific leg, not three disconnected sheets. Putting the relevant player, injury, weather, and opponent context under
  that leg removes redundant links while keeping deeper visualizations inside the detailed view.

### Complexity and risk

- **Complexity (`medium`):** Coordinating the removal of priced-in pills across the pick board, explorer, and docs while
  introducing a two-tier inline preview and detailed research flow spans multiple board and research seams and requires
  holding selection identity, neutral copy framing, and phone-width ergonomics in context.
- **Risk (`medium`):** The change alters primary picking and research screens where inline expand/collapse behavior,
  HTMX swaps, and mobile layout are only partially exercised by server-rendered HTML tests, though persistent state,
  grading formulas, and external API contracts are untouched.

## Overview

```mermaid
flowchart LR
  subgraph Pick["Pick Board"]
    ROW["Leg Row: line, odds, Hit chance, Price tag, ComboWarning\n(no priced-in pills or ? badges bubble)"]
  end

  subgraph Research["Consolidated Research"]
    CARD["Explorer Card\n(+ Add + native <details> toggle)"]
    PREVIEW["GET /research/bet/preview\n(click once, inline thesis + <=5 drivers + FD/DK strip)"]
    DETAIL["GET /research/bet\n(shared thesis + expanded drivers above charts)"]
    CARD -->|"1st tap (lazy HTMX)"| PREVIEW
    PREVIEW -->|"2nd tap (Full breakdown & charts)"| DETAIL
  end

  subgraph Shared["Zero-Credit SQLite Seam"]
    CTX["resolveBetContext + buildBetLineStory"]
  end

  PREVIEW --> CTX
  DETAIL --> CTX
  ROW -->|"Research link"| Research
```

## Consequences

- **Easier:** Evaluating a leg on mobile without losing scroll position, because the native `<details>` disclosure
  lazy-loads the line thesis, drivers, and FD vs. DK snapshot inline.
- **Easier:** Keeping the inline preview and detailed breakdown in sync, because `resolveBetContext` and
  `buildBetLineStory` share one zero-credit SQLite path.
- **Easier:** Maintaining `ApplySignals` and matchup sorting, because priced-in badge scoring and explorer
  `SignalCounts` filtering are gone while `Row.ComboWarning` and opposing defense EPA sorting remain.
- **Harder:** Filtering the Research explorer by qualitative traits like *Role bump* or *High volume*, since the
  `Signals` chip bar and `?signal=` filtering were removed.
- **Revisit:** Whether standalone `/research/games/{id}` and `/research/players/{espnID}` routes can be retired or
  folded in once unmatched-player repair and fallback links for kicked-off or `OTHER` legs have another home.

## Alternatives considered

- **Renaming priced-in pills instead of removing them:** Rejected because even softer labels on pick buttons imply a
  hidden edge; moving role, usage, injury, and matchup facts into a neutral *"Why this line is here"* preview gives
  honest context.
- **Jumping straight from explorer cards to `/research/bet`:** Rejected because full-page navigation on a phone loses
  scroll position and slows browsing; a two-tier inline preview then detailed view keeps the list light while preserving
  one-tap access to charts and all-book tables.
- **Pre-rendering previews on every explorer card:** Rejected because loading up to 50 player game logs and injury
  reports per filter click would bloat phone HTML and slow renders; lazy-loading on first tap via
  `hx-trigger="click once"` keeps initial renders light and re-toggles instant.
- **Custom JS accordion instead of native `<details>`:** Rejected because `<details>` works with HTMX out of the box,
  preserves keyboard and screen-reader semantics, and avoids new client-side state.
- **Keeping `Fits slip` as a row pill:** Rejected because *Best fits for this slip* and the Construction linter already
  surface slip correlation with full context, so dropping all four row pills eliminated the mixed badge pipeline in
  `internal/board/signals.go`.
- **Keeping *Full player sheet* and *Full game sheet* links on cards and `research_bet.html`:** Rejected because three
  competing links split single-leg evaluation across separate sheets; removing them from cards and `research_bet.html`
  while keeping the standalone routes mounted avoids collateral regressions.

## Implementation notes

- Removing `Row.Badge`, `PlayerGroup.Tags`, and explorer `Signal*` symbols from `internal/board` broke compilation in
  `internal/web/pick.go` and `internal/web/research.go` and invalidated `sys-badges` and `badges` assertions in the docs
  tests, so those minimal compile and test updates landed in Phase 1 alongside the board changes.
- `BetLineStory` and `GET /research/bet/preview` read strictly from cached SQLite tables and cap preview drivers at up
  to five rows; legs without cached game logs, nflverse weeks, or injury reports show fewer drivers, and missing or
  kicked-off selections render an inline empty state instead of an error.
- Legacy `?signal=` query parameters on `GET /research/explore` are silently ignored (returning HTTP 200 with normal
  results and no `signal=` push URL) so old bookmarks do not fail.

## Follow-ups

None.
