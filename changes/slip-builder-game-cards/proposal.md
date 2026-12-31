---
slug: slip-builder-game-cards
status: implementing
created: "2026-12-31"
summary: Show each game's lines and its +EV and Promising Picks counts on the slip builder's game card, drop every price call from the card, and link each count into the Signals screen for that game.
accepted_by:
    - adam
accepted_at: "2026-12-31T15:45:44Z"
area: board-and-research
complexity: low
risk: medium
---

# Lead slip builder game cards with lines and signals

## Context

The slip builder's game list is one card per upcoming game. It is the first thing anyone sees on Build, and on a phone
it is the only way into a game.

Today a card carries six rows: matchup and prop count, kickoff with venue and weather, spread and total with their
prices, moneyline, Price tag counts, and a "Top props" line. On the 2026-12-31 slate that looks like `17 Good`,
`58 Fair`, `34 Rip Off` across `103 props`, and a top-props line ranked by price score. Four of the six rows are about
prices, and a card is about 170px tall at 412px wide, so only about four games fit on a Pixel 8.

That is the wrong emphasis for this screen. A card is not a pick. It is a door into a game, and the things worth knowing
before opening it are when the game starts, what the lines say, and whether anything in it stood out. Prices do their
work on the leg, where the Hit chance sits beside them and the receipt explains them.

The board already counts, per game, how many unpicked legs are `+EV` and how many are `Promising Picks`. Those counts
never reach the card. Meanwhile the app built a whole Signals screen that lists every match with the reason it matched,
and its decision left open a per-game link from the board into that screen.

## Goals and non-goals

**Why now:** the Signals screen shipped yesterday and the card has not caught up. Every Sunday the card spends most of
its height on price calls that a person reading a game list does not act on.

**Goals:**

- A game card shows the matchup, kickoff, the spread and total as numbers, and how many `+EV` and `Promising Picks` legs
  the game has.
- No card shows a price, so no card needs a Hit chance beside one. The moneyline, the prices on the spread and total,
  the Price tag counts, and the price-ranked top-props line all leave the card.
- The card gets shorter: no more than four text rows at 412px wide, nothing scrolling sideways at 360px, and the first
  card starting no lower than it does today.
- Each count is one tap from the Signals screen filtered to that game and that signal, carrying the window and boost
  state the board already keeps. A zero count shows nothing, so a quiet game does not look worse than a loud one.
- The slate stays in kickoff order, the open game stays highlighted, and the "props not loaded" row keeps working.
- Every removed price call stays where it is today outside the card: the open game, the tray, the slip, research, and
  the Signals screen are unchanged.

**Non-goals:**

- No change to how any signal is computed, its thresholds, its cue rules, what earns a Price tag, or the Signals screen
  itself.
- No ordering of games by signal count, and no new sort control. The default stays kickoff.
- No change to the board's top signal chips and their slate-wide counts.
- No new provider calls, sync work, scheduled jobs, or credit spend. Every count comes from the board rows the page
  already loads.
- No change to the game card's link behavior, the pick board's windows, or any slip rule.

**Philosophy check:** it makes the game list easier to read and harder to misread as a price sheet. It could nudge
someone toward a game, so the counts stay quiet: nonzero only, kickoff order, and one tap from the Signals note that
small samples lie and a signal is a hint. A `+EV` count is not a claim about beating Vegas, because the tap beside it
says exactly what matched and why, and the same strict fair-reference rule still decides what counts. No price appears
without its chance, because no price appears. Every term on the card, `+EV` and `Promising Picks`, keeps its
plain-English explanation one tap away.

## Decision

Lead each card with the game and its lines, put the signal counts where the price calls were, and make each count a link
into the Signals screen for that game.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    CARD["Slate game card"] --> INFO["Matchup, kickoff,<br/>venue, weather"]
    CARD --> PRICE["Spread, total, moneyline<br/>with prices"]
    CARD --> TAGS["Good / Fair / Rip Off counts"]
    CARD --> TOP["Top props by price score"]
    CARD -->|"whole card"| DETAIL["Open game detail"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    CARD["Slate game card"] --> INFO2["Matchup, kickoff,<br/>lines without prices (changed)"]
    CARD --> SIG["+EV and Promising Picks<br/>counts (new)"]
    CARD -->|"whole card"| DETAIL["Open game detail"]
    SIG -->|"one tap"| SIGNALS["Signals screen,<br/>this game and signal"]
    GONE["Prices, Price tag counts,<br/>top props (removed from the card)"]
  end
```

This beats the obvious alternatives:

- **Keep the prices and add the counts.** Rejected: the card grows, and every price on it drags a Hit chance percent
  along with it.
- **Drop the prices but keep the Price tag counts.** Rejected: three pills reading 17 / 58 / 34 look like a grade for
  the game rather than a hint about legs, and they are still a price call.
- **Show the counts without a link.** Rejected: a count invites a tap, and a dead end there sends people hunting game by
  game for legs the app already lists with reasons.
- **Bring back filtering the game list by signal.** Rejected: the Signals screen replaced that on purpose, because one
  list of matching legs beats a narrowed list of games that hide them. Two answers to "show me the +EV legs" is what
  that decision removed.
- **Sort games by signal count.** Rejected: it ranks games by how much the app likes their legs, which is a push toward
  betting more of them.
- **Put the names behind the signals on the card instead of a top-props line.** Rejected for now: names without reasons
  are noise, and the count already leads to the reasons. Revisit if people ask who, not how many.

`complexity: low` because the counts already exist per game and the work is view-local: pass them to the card, draw them
outside the card link, and build a Signals link the board's chips already know how to build.

`risk: medium` because the card is the main path into every game on the busiest screen, its layout is checked by handler
tests and the phone audit rather than by types, and a wrong Signals link would land people on the wrong list.

One consequence outside this change: the designed but unbuilt price-tag explainer change covers Price tag count badges
on game cards. With the badges gone, that part of its design has nothing left to explain, so this change's design trims
it there rather than leaving an implementer to build for badges that no longer exist.
