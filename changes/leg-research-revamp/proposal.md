---
slug: leg-research-revamp
status: implementing
created: "2026-12-01"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-01T20:54:55Z"
area: board-and-research
complexity: medium
risk: medium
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
