# Close-out

## Overview

### Before

```mermaid
flowchart LR
  LEGS["Legs"] --> AVG["Average leg score"]
  LINT["Construction linter"] --> LETTER
  COST["Book's cut<br/>(only a hidden penalty)"] --> LETTER
  AVG --> LETTER["Parlay letter A–F<br/>(nearly always A)"]
  LINT -->|"paragraphs, repeated per leg"| SLIP
  LETTER --> SLIP["Slip, tray, suggestions"]
  LETTER --> RB["Record Book: good or shaky build"]
  LETTER --> EVAL["Market report: A–F rows"]
```

### After

```mermaid
flowchart LR
  LEGS["Legs"] --> CUT["Book's cut<br/>(always shown, in dollars)"]:::new
  LEGS --> CALL["One callout<br/>(only for a real problem)"]:::new
  LINT["Construction linter"] -->|"legs that fight"| CALL
  LINT -->|"everything else"| ROWS["Leg-link picture rows<br/>(sentence on tap)"]:::new
  LINT -->|"one-game pile"| NOTE["Quiet Note chip"]:::new
  ROWS --> SLIP
  NOTE --> SLIP
  CUT --> SLIP["Slip, tray, suggestions<br/>(ticket-check partial)"]
  CALL --> SLIP
  CUT --> RB["Record Book: cut bands,<br/>flagged or not flagged"]
  CALL --> RB
  CUT --> EVAL["Market report: cut bands"]
  LEGS --> SCORE["Build score<br/>(ranks suggestions, never shown)"]
  classDef new stroke-width:3px
```

No surface prints a Parlay letter or its score. No leg wears a `Fair Price` badge; `Good Price` and `Rip Off` keep theirs, and a fair leg's verdict sits in its Hit chance receipt. On the replayed 2026-12-29 clone the change fires a callout on 2 of 31 checked slips and spreads them across the four cut bands 2 / 19 / 6 / 4, while suggestion output is unchanged.

## Consequences

- **Easier:** a ticket says what it costs in dollars, so the group can compare builds without decoding a letter. The receipt names the costliest legs and compares against a single `-110` bet.
- **Easier:** a slip with nothing wrong says nothing. One callout, at most, replaces praise that was wrong about a quarter of the money going to the book.
- **Easier:** findings are one row each (pictures, symbol, short label), the sentence is a tap away, and a slip shows at most three rows before a `+N more` control. The same-game point now lives once, in the cut receipt.
- **Easier:** the Record Book sorts by cut band and by whether a callout fired, so a loss on an unflagged build no longer reads as bad luck on a "good build".
- **Easier:** `Fair Price` no longer takes room on nearly every leg, so `Good Price` and `Rip Off` stand out.
- **Harder:** the cut is an estimate. Legs without a two-way price use a typical hold, same-game discounts are left out, and unpriceable legs drop from the total. The copy says "about" and adds notes, but a reader can still over-trust the number.
- **Harder:** the hidden build score still exists for ranking only, so a maintainer must resist surfacing it. `ScoreParlay` and `TicketHoldPct` results did not change, and a snapshot test pins suggestion order.
- **Harder:** a Versus player sees only their own ticket's cut, callout, and rows. A finding that names another player's leg is dropped, so a player whose only conflict crosses tickets can get no callout after reveal.
- **Harder:** the market report's published snapshot key moves to `eval/market-eval-v5/`, and its JSON fields renamed to `cut_bands` and `avg_cut_pct`.
- **Revisit:** callout rarity. Two of 31 real slips is the point; if `earned-price-tags` thresholds shift and more than about a quarter of real slips get a callout, stop and report instead of tuning the rule here.
- **Revisit:** the short labels. The design flagged that four words can confuse more than a paragraph, and no member check was recorded in this change.

## Alternatives considered

- **Move the letter cutoffs.** Rejected: a curve makes more C's, but nobody could say what a C means, and an average still hides a bad leg.
- **Only call out bad builds.** Rejected: most tickets would show nothing, and the cost of a parlay would stay hidden.
- **Only shorten the sentences.** Rejected: a shorter paragraph is still a paragraph and still repeats under every leg.
- **Hide findings behind one "3 notes" button.** Rejected: legs that help or hurt each other are worth seeing at a glance.
- **Keep a quieter gray `Fair Price` badge.** Rejected: it still takes room on every row to say nothing stands out.
- **Grade the cut itself A to F, or color it.** Rejected: the cut mostly grows with leg count, so a letter or a red cut would nag people for liking long parlays.
- **Draw connector lines between linked legs.** Rejected: linked legs are often far apart, and a teammate's leg is not in the tray list.
- **Return an empty tag for a fair leg, or delete the numeric score.** Rejected: an empty tag already means "not graded" and board pools skip it; highlights, the optimizer, and starter bases sort by the score.
- **Use the typed sportsbook price in the cut.** Deferred: `record-real-wager-odds` has to make that price trustworthy first.

## Implementation notes

- The plan's cut math was right but its types were thin. `LegCost` had no listed fields, and `BookCut` and `Callout` lacked the receipt's comparison sentence and the row symbol kind, so all three grew in the analyzer rather than in templates.
- `ForViewer` alone was not enough for Versus. It keeps its any-viewer-leg lint filter, so a new `ReviewedSlip.ForTicket` on top of it drops findings that name another player's leg. Every Versus slip path uses it, before and after reveal.
- A leg whose market has no baseline hold but carries a no-vig fair reference now counts as known, which keeps `BookCut.Share` equal to `TicketHoldPct`.
- The design's per-code short labels collided: `one_game_pile` builds its count dynamically and `same_game_parlay` uses "2 in one game", so the label matches the slip.
- The design predicted cut bands of 2 / 19 / 7 / 3. The replay gave 2 / 19 / 6 / 4 because one slip at a 29.76% cut rounds to about $30 under the shared band rounding that matches the Record Book.
- Severity is no longer carried by color alone: `leg-link` rows always carry a screen-reader and opened-row severity label.
- Two pre-existing failures had to be fixed to get the gate green: an `unparam` lint error in `addScreenshotSlip`, and a singleflight test that released callers before they had started.
- Main split `web/tailwind/input.css` into per-component sheets mid-run, so the new leg-link and note rules moved into those sheets.
- `docs/concepts/analyzer.md` and `docs/concepts/slips.md` were already over their line budgets, so the budgets moved up rather than dropping needed detail.
- Limits a reader will hit: the cut chip hides when no leg has a known cut, a sub-dollar or negative cut reads "less than $1" and never says the ticket beats the book, and an ungraded leg's receipt has no Price part at all.

## Follow-ups

- Publish the v5 market report snapshot (`eval/market-eval-v5/`) through the normal deploy/report workflow before serving a fresh market report.
- Fix leg-link's opened leg chips: they link to `#slip-leg-{id}` even when a Co-Op teammate's leg is not in the tray list, so the anchor can be missing. Either resolve an owner-scoped anchor or drop the link on that surface.
- Decide what a revealed Versus ticket should show when a player's only problem crosses tickets, since `ForTicket` drops it today.
- Show the short finding labels to two members and ask what each one means; change any label that reads as a tip or a puzzle.
- Rename `CatalogParlay` and the guide view field `.Parlay`, which still carry the old grade name while holding the cut and callout rows.
- Fold the typed sportsbook price into the cut once `record-real-wager-odds` lands, and re-measure the callout rate.
- If `price-tag-badge-explainer` lands, its `Fair Price` explainer is now needed only on the Record Book and market report tables, so its proposal needs that edit.
