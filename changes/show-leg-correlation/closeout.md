# Close-out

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
