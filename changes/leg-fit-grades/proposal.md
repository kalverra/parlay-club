---
slug: leg-fit-grades
status: implementing
created: "2026-11-28"
summary: Grade each leg by what it does for the ticket it sits on, price same-game legs the way books actually price them, and show how likely the whole ticket is to hit next to its letter.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-29T01:06:42Z"
area: analyzer
amends:
    - glossary
complexity: high
risk: medium
---

# Grade legs by how they fit the parlay

## Context

The app exists so friends can build a parlay together, have fun, and still make bets that are plausible and reasonable.
A leg's grade should answer the question people actually ask when they add a pick: "Is this good for *our* ticket?"
Today it answers a different question: "Is this one leg fairly priced on its own?"

Running ordinary slips through the active engine (`EngineV2`) shows six problems.

| Slip                                          | Leg letters | Slip grade         | Hit chance  | Book cut |
| --------------------------------------------- | ----------- | ------------------ | ----------- | -------- |
| 2 × -110 spreads, separate games              | B, B        | B 77 · Solid Build | 25%         | 9%       |
| 8 × -110 spreads, separate games              | B × 8       | B 77 · Solid Build | 0.4%        | 31%      |
| -455 favorite at fair price, alone            | A           | A 86 · Tight Build | 82%         | 0%       |
| Team -3 + same team ML (books won't combine)  | B, A        | A 98 · Clean Build | 50%         | 0%       |
| Allen pass O + Shakir rec O + game Over (SGP) | A, A, B     | A 98 · Clean Build | 21%         | 0%       |
| Allen pass O + game Under (SGP)               | A, B        | C 61 · Self-Sabotage | 21%       | 22%      |

**1. A leg's letter ignores the slip.** A leg's score is its price against the fair line, plus caps for unpriced risk.
The leg's Script Fit meter reads only that leg's own spread and total, and never moves the letter. So a leg carries the
same letter on the board, in the tray, and on every slip. In the last row, Allen's over keeps its A while it fights the
Under and drags the ticket to C. Nothing on the leg tells the group which pick is the problem.

**2. Same-game parlays are priced as if books multiply leg odds. They don't.** The ticket price is the product of each
leg's odds. Books price correlation into same-game parlays, so the real payout on a correlated stack is shorter. The
engine sees the full correlation lift as free value, then adds a +4 to +6 stack bonus on top. A plain shootout stack
grades A 98 with a 0% book cut. Team -3 plus the same team's moneyline also grades A 98 "Clean Build" right next to a
Danger warning that DraftKings and FanDuel won't take that combo. Cleanest Builds generates same-game combos through
this path, so the app recommends these tickets first.

**3. The slip grade adds little the leg letters don't already say.** Across separate games the slip score is the
geometric mean of the leg prices. An eight-leg ticket at -110 grades the same "Solid Build" as a two-leg ticket, though
it hits about 0.4% of the time and the book keeps 31%. Hit chance is display-only. A typical slip is four friends × two
legs, so most real tickets land in this zone.

**4. A fair price is not the same as a useful leg.** A -455 favorite at fair price grades A "Tight Build". The chalk
warning on the same leg says it "only bumps the payout 1.22× but still busts the slip about 18% of the time." The grade
and the heads-up disagree.

**5. Warnings and grades run on separate tracks.** Book-ineligible combos (Danger) and chalk (Warn) never touch a
letter. People see a green-ish A and an amber warning about the same pick.

**6. Letters bunch around the book's vig.** Every standard -110 leg grades B 77. Most letter movement comes from how
much hold the book charges, which friends control only by shopping lines. The letter mostly grades the sportsbook, not
the choices the group made.

```mermaid
flowchart LR
  Leg["Leg price vs. fair"] --> LegLetter["Leg letter (same on every slip)"]
  LegScript["Leg's own spread/total"] -.->|"display only"| LegLetter
  Product["Ticket price = product of leg odds"] --> SlipPrice["Slip price score"]
  Copula["Copula correlation"] --> SlipPrice
  Copula -->|"+4 to +6 bonus again"| SlipLetter["Slip letter"]
  SlipPrice --> SlipLetter
  Hit["Ticket hit chance"] -.->|"display only"| SlipLetter
  Warn["Warnings: ineligible combo, chalk"] -.->|"no effect"| SlipLetter
  SlipLetter --> Highlights["Cleanest Builds"]
```

## Goals and non-goals

The season is underway and every slip, tray, and highlight shows these letters. The last change made the letter honest
about price. This one makes it useful for building a ticket together.

**Goals:**

- **A leg's grade on a slip says how it fits that slip.** It rests on what the leg does to the ticket: whether it helps
  or fights the other legs' game script, how much payout it adds for the hit chance it costs, whether it duplicates
  another leg or makes a combo books won't take, and its price. The same pick can grade differently on two slips, and
  the grade names why in a sentence a friend would say ("Pairs with Mike's Allen over: if it's a shootout, both hit").
- **Each leg gets a friendly role.** A short tag says what the leg is doing for the ticket, such as Anchor, Stack piece,
  Payout kicker, or Lone wolf. Roles describe; they never blame the friend who picked it.
- **Same-game legs are priced the way books price them.** The engine never assumes a same-game ticket pays the product
  of its leg odds. Correlation shows up as script fit (the story the legs tell together), not as free value.
- **Show how likely the ticket is to hit, every time.** Every slip grade carries a plain reach label from realistic to
  lottery, with the hit chance as a percentage, so a group sees what its slip size and picks add up to before anyone
  places a bet.
- **Warnings and grades agree.** A heads-up that a combo won't book, a leg duplicates another, or a leg is near-dead
  weight also shows in that leg's fit, so the letter and the warning never contradict.
- **Cleanest Builds suggests the best fits for this slip.** With a slip open, highlights rank board legs by how they
  would fit the legs already on it.
- **On the board with no slip, legs keep a plain price grade.** Browsing without a slip still shows whether a pick is
  fairly priced.

**Non-goals:**

- Blocking any pick, or capping slip size. Every leg stays allowed; reach and fit are advice.
- Telling people to bet fewer legs. The group sets slip size; the app shows what it means and stays friendly.
- New API calls, a sportsbook same-game-parlay price feed, or LLM calls. Everything stays plain Go over cached data.
- Retraining the prop model, changing fair reference resolution, or loosening the real-line gate.
- Persisting grades in SQLite.
- Ranking or scoring friends against each other on fit. The Record Book stays about results.

## Decision

Grade each leg by what it does for the ticket it sits on, price same-game legs the way books actually price them, and
show how likely the whole ticket is to hit next to its letter.

### Before

```mermaid
flowchart LR
  Price["Leg price vs. fair"] --> LegLetter["Leg letter"]
  Product["Product of leg odds"] --> SlipLetter["Slip letter"]
  Copula["Copula"] -->|"value + bonus"| SlipLetter
  Warn["Warnings"] --> UI["Glance card / drawer"]
  LegLetter --> UI
  SlipLetter --> UI
  LegLetter --> HL["Cleanest Builds (best price on board)"]
```

### After

```mermaid
flowchart LR
  Price["Leg price vs. fair"] --> Fit["Leg fit on this slip"]:::new
  Others["Other legs on the slip"]:::new --> Fit
  Copula["Copula"] -->|"script fit only"| Fit
  SGP["Same-game price with book's correlation cut"]:::new --> SlipLetter["Slip letter"]
  Warn["Warnings: ineligible, duplicate, chalk"] --> Fit
  Fit --> Role["Role tag: Anchor, Stack piece, Payout kicker, Lone wolf"]:::new
  Fit --> SlipLetter
  Reach["Reach: realistic → lottery, hit %"]:::new --> UI["Glance card / drawer"]
  Fit --> UI
  Role --> UI
  SlipLetter --> UI
  Fit --> HL["Cleanest Builds (best fits for this slip)"]
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

A leg's fit comes from comparing the ticket with and without that leg: what it adds to payout, what it costs in hit
chance, how it moves script fit, and whether it trips a combo or duplicate rule. That one comparison explains every case
in the table above. The -455 favorite adds 1.22× for an 18% bust risk. The moneyline duplicates the spread. Allen's over
fights the Under. Same-game tickets use the correlated fair chance with an assumed book cut, so a stack earns credit for
telling a coherent story, not for a payout books don't offer.

This beats the obvious alternatives. Adding a leg-count penalty back to the letter would punish the app's whole point
and still say nothing about which leg fits. Keeping per-leg price grades and adding more warnings leaves the letter and
the heads-up fighting. Buying or scraping real same-game prices would spend scarce credits and add an integration the
product rules rule out; an assumed cut, checked offline against the ticket prices members already log as wagers, gets
most of the honesty for free.

Reach sits next to the letter rather than inside it. The letter grades how well the ticket is built; reach says how long
the shot is. A well-built eight-leg lottery ticket is a fine thing to have fun with, and the label says so plainly ("B ·
Lottery ticket, 0.4% to hit"). Whether reach should also cap the letter past some point is the main open question for
the design.

- **Complexity: high.** The leave-one-out fit has to stay consistent across the slip panel, tray, highlights, and evals,
  the same-game pricing change touches the subtle copula and SGP-tax invariants, and an easy surface fix (relabeling the
  leg letter) would leave the old price-only math in place.
- **Risk: medium.** Every grade surface changes and copy tone is only partly tested, but no persistent state changes,
  grading stays pure Go with strong table-test coverage, and the cases above become direct regression tests.

The glossary's **Build grade** entry is amended because a leg's grade on a slip now measures fit with that slip rather
than standalone price. The change coins **Leg fit**, **Leg role**, and **Reach**.

### Open questions for the design

- Should reach cap the slip letter below some hit chance (for example, under 0.2%), or stay a separate label only?
- What assumed same-game book cut to start with, and whether logged wager odds are enough to check it.
- How much a friend's own legs vs. the whole slip should drive the tray's fit preview while they're still picking.
