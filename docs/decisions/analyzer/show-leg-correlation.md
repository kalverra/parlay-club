---
id: adr-show-leg-correlation
title: Show which legs move together, and by how much
type: decision
summary: Name the same-game leg pairs on a slip that past games say move together or pull apart, and show how often pairs like them landed beside what multiplying says, without changing any chance or price.
area: analyzer
touched:
    - cmd/server
    - internal/eval
    - internal/web
    - web/static
    - web/templates
related:
    - docs-hub
    - routes
    - slips
closed: "2026-12-31"
builds_on:
    - adr-measure-ticket-chance
---

# Show which legs move together, and by how much

## Context

Every percentage on a ticket assumes its legs are independent, and nothing on a slip says where that assumption is
furthest off. The construction linter flags a handful of hand-written shapes (a passing over beside a same-team
receiving over, and a few more) with one fixed line of copy, plus a Yellow heads-up when two legs share a game. Those
are pattern rules, not measurements. They do not say which of this slip's own pairs move together, in which direction,
or by how much.

The archive can answer that. In the 2026-12-29 archive a same-player pair (receiving yards over plus that player's
receptions over) landed together about 35% of the time, against 20% if the two were unrelated. A quarterback's passing
over plus his own receiver's yards over landed 29% against 23%. Opposite directions on one player (receiving yards
under, receptions over) landed 7% against 22%. About 2,760 pair archetypes have at least 30 pairs behind them. The
linter covers none of the 103 same-player archetypes that already stand out, and those are 40 of the 50 strongest.

This is the normal case, not a corner. In production, 27 of 37 slips hold at least one same-game pair, 76 pairs in all.

So a member with a same-game parlay sees a combined chance and a combined price that are both products, with no way to
tell which legs make the real ticket likelier than the number says, which make it less likely, and that the book will
pay less than the multiplied price when legs move together. Most members do not know that, which is the gap this closes.

## Goals and non-goals

**Goals:**

- Before kickoff, the slip screen names each same-game pair past games say moves together or pulls apart, and shows two
  percents: how often pairs like it landed together, and what multiplying says. The number of past games is one tap
  away.
- The figures read as an average of past pairs like this one, never as this pair's own chance.
- Three answers stay distinct: a clear link, no clear link in past games, and not measured. Neither of the last two
  reads as "independent".
- A pair counts as measured only when its legs look like the ones we measured. An alternate line far from the main
  number says "not measured".
- A wide interval reads as a range, a narrow one as "about", and nothing shows a decimal.
- A slip with many legs in one game stays short on a phone: the strongest few pairs show, and the rest are one tap away.
- The copy states plainly what it means for the numbers already on screen: the ticket's chance and price still multiply
  legs, and books usually pay less when legs move together.
- The readout changes no chance, Price tag, or Parlay grade, never slows or breaks the slip screen, and leaves the
  screen as it is today when there is no report to read.
- On a Versus slip it reads only the viewer's own ticket.
- Every new word is one tap from plain English.

**Non-goals:**

- No change to the combined hit chance, live chance, Price tag, or Parlay grade. Correcting the ticket's chance is a
  separate change.
- No pre-placement same-game price and no fitted book margin.
- No expected value on same-game pairs.
- Not on the pick board or its picks sheet, research pages, highlights, Record Book replay, live or settled slips, or
  public share links. The picks sheet is mid-redesign; adding the readout there is a follow-up once that lands.
- No reading of three or more legs together. Pairs only, and pair figures are not to be multiplied up.
- No change to the construction linter's rules, even where a measured pair disagrees with one.
- No new provider calls or scheduled jobs: the numbers come from the offline evaluator's cached report.

**Philosophy check:** it makes the existing numbers understandable and the same-game tax visible, and it cannot push
anyone to bet more, because it changes no price and no chance. The one real risk is a reader taking "these hit together
more often than the math assumes" as good news, so the copy must say in the same breath that books usually pay less for
it and that the app's own percentages are unchanged. Pairs that pull apart get the same prominence as pairs that move
together. Every figure is a percent, never a factor or "x in y".

## Decision

Name the slip's own same-game pairs that past games say are linked, show how often pairs like them landed beside what
multiplying says, and say plainly where we see no link or have no measurement.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    SLIP["Slip with legs in one game"] --> PILLS["Per-leg Hit chance pills"]
    SLIP --> COMBINED["Combined chance and price<br/>legs multiplied"]
    SLIP --> LINT["Construction linter<br/>hand-written Green shapes<br/>one fixed note"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    SLIP["Slip with legs in one game"] --> PILLS["Per-leg Hit chance pills"]
    SLIP --> COMBINED["Combined chance and price<br/>legs multiplied (unchanged)"]
    SLIP --> LINT["Construction linter<br/>hand-written Green shapes"]
    TABLE[("Measured pair lifts<br/>offline evaluator (new input)")]
    PAIRS["Pair readout, loaded after the slip<br/>(new)"]
    LINKED["Clear link<br/>two percents and what it means"]
    NONE["No clear link in past games"]
    GAP["Not measured"]
    TABLE --> PAIRS
    SLIP --> PAIRS
    PAIRS --> LINKED
    PAIRS --> NONE
    PAIRS --> GAP
  end
```

This beats the obvious alternatives:

- **Fold it into a corrected ticket chance.** Rejected: changing a number and explaining a number are different risks.
  Explaining first ships value without touching grading or replay, and it shows whether members understand the read
  before any number moves.
- **Show a bare correlation number.** Rejected: a factor means nothing to a friend who hates math. Two percents side by
  side and one plain sentence do.
- **Apply the measured link to this pair and print its own joint chance.** Rejected: that is a corrected chance under
  another name, and it would sit beside a ticket chance that disagrees with it.
- **Add it to the linter as more Green and Red findings.** Rejected: Red findings lower the Parlay grade, and the linter
  is a set of hand-reviewed rules that also runs in replay, where today's measurements would rewrite old grades.
- **Estimate correlation with a formula instead of the archive.** Rejected: it would be a guess in the one place we have
  thousands of scored pairs.
- **Show it only where the linter already fires Green.** Rejected: the strongest pairs in the archive are same-player
  props, which no current rule covers.

`complexity: medium` because an archive-derived table has to reach the analyzer through the already-cached offline
report without slowing the slip screen, the readout has to name pairs exactly the way the evaluator does, and it adds
copy that must hold up in three states. `risk: medium` because a wrong or over-precise figure on a slip misleads a
member about a bet in a way only copy tests and rendering checks catch, and a missing report has to show nothing rather
than a guess or a slip full of "not measured". Nothing here moves money, blocks a pick, or changes a grade.

It depends on `measure-ticket-chance`, which turns the pair archetypes into an estimate for every pair with enough
evidence instead of the few that clear zero, and removes the duplicate legs that mislabel pairs today. It prices nothing
and changes no number the app shows, so it stays inside the SGP guardrails decision's non-goals; a later change that
corrects the chance will need to amend that decision.

## Overview

### Before

```mermaid
flowchart LR
  SLIP["Slip with legs in one game"] --> PILLS["Per-leg Hit chance pills"]
  SLIP --> COMBINED["Combined chance and price<br/>legs multiplied"]
  SLIP --> LINT["Construction linter<br/>hand-written Green shapes"]
  CACHE["eval.ReportCache"] --> DOCS["GET /docs/market-eval only"]
```

### After

```mermaid
flowchart LR
  SLIP["Slip with legs in one game"] --> PILLS["Per-leg Hit chance pills"]
  SLIP --> COMBINED["Combined chance and price<br/>legs multiplied (unchanged)"]
  SLIP --> LINT["Construction linter<br/>hand-written Green shapes"]
  SLOT["Lazy slot after the review block<br/>open and pre-kickoff locked slips"] --> ROUTE["GET /slips/{id}/pairs"]
  SLIP --> SLOT
  ROUTE --> READ["eval.ReadPairs<br/>shared archetype naming"]
  CACHE["eval.ReportCache.Get"] --> ROUTE
  READ --> LINKED["Clear link<br/>two percents, range or about"]
  READ --> NONE["No clear link in past games"]
  READ --> GAP["Not measured"]
```

## Consequences

- **Easier:** a member can see which same-game pairs past games say move together or pull apart, how often they
  landed, and what multiplying says, without touching any chance, price, or grade.
- **Easier:** estimator and reader share `pairArchetype`, `gameFavDogTeams`, and `analyzer.Lint`, so archetype names
  cannot drift silently; the agreement fixture now covers cross-team spread-plus-moneyline pairs in both directions.
- **Easier:** the slip page and panel never load the report, so a cold cache, missing report, or error leaves the screen
  exactly as it was.
- **Harder:** any change to archetype naming, game-team resolution, or the published report format now has a second
  consumer, and the agreement tests must be extended to keep the readout aligned.
- **Harder:** copy must keep saying "pairs like this," show both directions with equal prominence, and not read as a
  tip; the measured "move together" result is the easiest thing on the card to misread.
- **Revisit:** ask two members what the card told them, as the proposal's risk check. If they read it as good news or
  as this pair's own chance, tighten the copy before extending the readout.

## Alternatives considered

- **Fold the measurement into a corrected ticket chance.** Rejected: changing a number and explaining a number are
  different risks. Shipping the explanation first touches no grading or replay and tests whether members understand it
  before any number moves.
- **Show a bare correlation factor or the lift alone.** Rejected: a factor means nothing to most members; two percents
  beside one plain sentence carry the same fact.
- **Print the pair's own estimated joint chance.** Rejected: that is a corrected chance under another name and would
  contradict the ticket chance shown beside it.
- **Add measured links to the construction linter as findings.** Rejected: Red findings lower the Parlay grade, and the
  linter also runs in replay, where today's measurements would rewrite old grades.
- **Estimate correlation with a formula.** Rejected: a guess where the archive already holds thousands of scored pairs.
- **Show the readout only where the linter fires Green.** Rejected: the strongest archive pairs are same-player props
  that no current linter rule covers.
- **Load estimates into the binary.** Rejected: the numbers refresh nightly and would go stale between deploys.
- **Put the reader in `analyzer`.** Rejected: `analyzer` cannot import `eval`, so archetype naming would need a second
  copy.
- **Read the report while building the slip page.** Rejected: a cold start can wait up to five seconds per storage
  request. A lazy fragment keeps the slip usable meanwhile and simply removes its slot on failure.

## Implementation notes

- The design's rule that rounded observed and expected percents must differ can never fire once the 2-point lift rule
  passes, because adding 2 or more points always changes the rounded whole percent. It is implemented and unit-tested
  directly on `pairLinkedState`, but the `ReadPairs` table tests only the reachable linked, no-link, and not-measured
  cases.
- Linked rows also show their two leg names (`{legA} + {legB}`), though the design's copy table put names only on
  no-link and not-measured rows. Naming each pair on the ticket is required by the proposal's goal.
- The reader originally resolved favorite/dog sides with empty home and away names, so a slip holding one team's spread
  and the other team's moneyline showed "not measured" instead of the estimator's archetype. `ReadPairs` now takes the
  slip's games and passes their real home and away names to `slipFavDogTeams` and `analyzer.Lint`, falling back to a
  stub only for a game the slip does not carry.
- Limits: pairs only; three or more legs are not read together, and pair figures must not be multiplied up. Alternate
  spreads and legs outside the archetype's measured chance range read as not measured. The readout appears only on
  open and pre-kickoff locked slips, never on live, graded, share, Versus lobby/revealed, research, replay, or picks
  sheet views. Versus reads only the viewer's own legs. A missing report, cache error, or estimate-free report (as in
  the sandbox, whose history is under 20 games per archetype) shows nothing.
- The raw report figures are deliberately unavailable on the slip; only whole percents, the "about" versus range
  wording, and the pair/game sample behind one tap are shown.

## Follow-ups

- Run the two-member comprehension check on the card's wording, especially whether "Move together" reads as betting
  advice and whether users understand the figures are averages of past pairs.
- Add the same pair readout to the picks sheet once `slip-builder-redesign` lands, outside the slip screen route and
  slot.
- If members understand the readout, design a separate change that applies measured pair lifts to the ticket's
  combined chance and price; it will need to amend the SGP guardrails decision and should not reuse the readout's copy
  as a substitute for a corrected chance.
- Consider same-game expected value, pre-placement same-game pricing, and a fitted book margin later; all were
  explicit non-goals here.
