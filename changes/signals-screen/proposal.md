---
slug: signals-screen
status: implementing
created: "2026-12-31"
summary: Give +EV, Good Price, and Promising Picks their own screen that lists every match, says why each leg matched, and lets friends filter, sort, and add legs without leaving the list.
accepted_by:
    - adam
accepted_at: "2026-12-31T14:41:49Z"
area: board-and-research
complexity: medium
risk: medium
---

# Dedicated Signals screen

## Context

The pick board has three signal chips: `+EV`, `Good Price`, and `Promising Picks`. Tapping one does two things. It
narrows the game list to games with a match, and it drops a preview of matching legs above that list.

The preview fails in two ways:

- **It stops at 8 legs.** A normal NFL slate has far more, for example 25 `Promising Picks` or 248 `Good Price` legs.
  The preview then tells friends to open each game to find the rest.
- **It never says why a leg matched.** A row shows the leg, matchup, Hit chance, price, and `+ Add`. The app worked out
  the edge, the market comparison, or the stats cues to pick that leg, then threw the reason away. There is no sort, no
  market filter, and no link to the leg's research.

The one line of copy above the preview is also wrong for `Good Price`. It says the price beats the market median. The
tag really means nothing about the price is bad: many `Good Price` legs only match the median, and some have too few
books to compare at all.

Anyone browsing for a leg on a phone hits this on the first tap.

## Goals and non-goals

**Why now:** The app already computes every signal from cached data. Only the list and the reasons are missing.

**Goals:**

- Friends can browse every unpicked match for a signal on one phone-first screen. It loads in batches so 248 legs stay
  quick, and its count always equals the count on the chip they tapped.
- Every row says why it matched in one short line, using only what the app knows:
  - `+EV`: how far the price beats the fair odds, and whose fair odds.
  - `Good Price`: how the price compares with the median book, plus the hold when known. When the price only matches the
    median, or too few books priced it, the row says that instead of implying a bargain.
  - `Promising Picks`: which stats cues agreed.
- Every price keeps its Hit chance beside it as a percent. Each signal's name is one tap from plain English, and the
  screen says plainly that good signals still lose often and small samples lie.
- Friends can filter by market, game, and kickoff window, and sort by signal strength, Hit chance, or kickoff.
- Friends can add a leg to the slip they came from and keep their place in the list. Tapping a leg opens its research,
  and Back returns to the same tab, filters, and sort.
- The pick board keeps its chips and live counts. Tapping one opens the Signals screen on that tab.
- The guardrails hold: no paid API calls of its own, plain rules only, kickoff locks and Versus rules and privacy
  enforced. Rows stay at most 64px tall at 412 × 915 and 448 × 997, and nothing scrolls sideways at 360px.

**Non-goals:**

- Changing the math, thresholds, or cue rules behind any signal, or what earns a `Good Price` tag.
- New data sources, scheduled jobs, background refreshes, or database tables.
- Adding several legs at once, or suggesting how many to add.
- Selling signals as locks, tout picks, or a way to beat Vegas.
- Replacing game-first browsing, or adding a tab to the main navigation.
- Alternate lines. The list covers the same main lines the chips count today.

## Decision

Give signals their own screen for the current slip, opened from the chips on the pick board and built from the board
data the app already loads, with the reason for each match kept instead of dropped.

The chips stop filtering the game list. The Signals screen's game filter does that job better, because it shows the
matching legs rather than the games that hide them. Keeping both would leave two answers to "show me the `+EV` legs".

### Before

```mermaid
flowchart LR
  SIGNALS["Signal checks"] -->|"yes or no (reason dropped)"| PICK["Pick board"]
  PICK -->|"tap signal chip"| PREVIEW["8-leg preview<br/>+ narrowed game list"]
  PREVIEW -->|"the rest"| DEADEND["Open each game"]
```

### After

```mermaid
flowchart LR
  SIGNALS["Signal checks<br/>(reason kept)"] -->|"counts"| PICK["Pick board<br/>(chips + every game)"]
  SIGNALS -->|"legs and reasons"| SCREEN["NEW: Signals screen<br/>(tabs, filters, sort)"]
  PICK -->|"tap signal chip"| SCREEN
  SCREEN -->|"+ Add, stay in the list"| SLIP["Current slip"]
  SCREEN -->|"tap leg"| RESEARCH["Leg research"]
  RESEARCH -->|"Back"| SCREEN
```

This beats the obvious alternatives:

- **Show the full list inside the pick board.** No new screen, but tabs, filters, and sorts would crowd a board built
  for browsing by game.
- **Keep the 8-leg preview and add a reason line.** Friends would still hunt game by game for the other 17
  `Promising Picks` or 240 `Good Price` legs.

**Ratings:**

- **Complexity (`medium`):** The work crosses the signal rules, the board data, a new slip screen, and the old chip
  filter it replaces, and each must keep the same counts, Versus rules, and kickoff locks.
- **Risk (`medium`):** A mistake can mislead with a wrong reason or break a main path into adding legs, but it cannot
  lose data. Unit and route tests cover the rules and privacy; layout and tap behavior lean on the phone audit and a
  manual pass.

**Philosophy check:**

- **Better understood:** Each leg shows why it stood out, beside its Hit chance.
- **No push to bet more or chase:** One leg at a time, the slip's leg limit still applies, and no row urges anyone on.
  An empty tab is a fine answer and says so.
- **No claim to beat Vegas:** Results are "worth a closer look", never winners. A `Good Price` that only matches the
  market says so.
- **Five seconds on a phone:** One leg, one chance, one price, one reason per row.
- **Warn, never block:** Signals are advice. Every other leg stays available on the pick board.
