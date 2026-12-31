---
id: adr-ticket-cost-callouts
title: Replace the Parlay grade with the book's cut and one callout
type: decision
summary: The Parlay grade letter goes away; tickets show about how much the book keeps, one callout at most, and findings as short picture rows, and legs stop wearing a Fair Price badge.
area: analyzer
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - cmd/eval
    - cmd/server
    - internal/analyzer
    - internal/board
    - internal/eval
    - internal/record
    - internal/refresh
    - internal/replay
    - internal/research
    - internal/sandbox
    - internal/web
    - scripts
    - web/static
    - web/tailwind/components
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - architecture
    - docs-hub
    - glossary
    - phone-ui
    - record-book
    - routes
    - sandbox-replay
    - slips
closed: "2026-12-31"
builds_on:
    - adr-earned-price-tags
---

# Replace the Parlay grade with the book's cut and one callout

## Context

Every slip gets a Parlay grade from `A` to `F`. Almost all of them get an `A`, so the letter tells the group nothing.

Measured on the 2026-12-29 prod clone, replaying the prices from before kickoff:

| Slips | A | B | C | D | F |
| ----- | --- | --- | --- | --- | --- |
| Real settled slips that could be graded (31) | 26 | 5 | 0 | 0 | 0 |
| Synthetic 2–6 leg parlays (8,750) | 2,817 | 5,702 | 228 | 3 | 0 |
| Synthetic, with guessed hold no longer scored | 5,701 | 3,015 | 34 | 0 | 0 |

The last row is where things stand now that `earned-price-tags` has landed. On the same real slips it means about 28 of
31 A's.

- **A is the default.** A leg starts at 90 and an `A` starts at 85, so an `A` mostly means we found nothing to say.
- **Averages hide bad legs.** 11 of the 31 real slips held a `Rip Off` leg, and none scored below a `B`.
- **The penalties barely fire.** No real slip had a Red finding or bloat.
- **The praise is wrong.** An `A` reads "Clean ticket. Let it ride." on real tickets where the book keeps about a
  quarter of the money. That cuts against our own belief that parlays are the expensive part.
- **Yellow is noise.** 28 of the 31 real slips carry a Yellow finding, and 27 of them have one just for putting two or
  more legs in one game, which is how this group likes to bet.
- **Findings are a wall of text.** One four-leg slip on a phone shows two yellow paragraphs, a same-game line, and the
  same five-line "Pass-catch stack" paragraph under both legs it names. The text spells out full player names and lines
  that are already on screen, and it pushes the legs themselves down the page.
- **`Fair Price` is a badge for nothing.** It is the default tag, on 82% of archived legs, and often means only that no
  book gave us something to compare. A bright pill on nearly every leg makes `Good Price` and `Rip Off` harder to spot.
- **The Record Book inherits it.** Every real slip graded `A` or `B`, so every loss is a "Tough Beat" on a "good build"
  and "Book Donation" never appears.

We already compute a number that does tell tickets apart: how much of the money the book keeps. On the same 31 slips it
runs from about 11% to about 30% (10th to 90th percentile), while the scores bunch between 82 and 89.

## Goals and non-goals

**Why now:** `earned-price-tags` pushed the letters further toward `A`, and its own notes ask for a follow-up. The
callout also lands in the same spot as the findings, so one tidy callout above today's paragraphs would fix nothing.

**Goals:**

- No surface shows a Parlay letter or its score.
- Every ticket with priced legs shows the book's cut as dollars, such as "Book keeps about $17 of every $100". One tap
  shows a simple picture, the legs that cost the most, and what a plain bet costs for comparison.
- A ticket shows at most one callout, and only for a real problem: legs that fight, a `Rip Off` leg, or a long build
  that pays little. It names the legs and what to change.
- A ticket with no problem shows no verdict and no praise.
- Putting legs in one game becomes a plain note, not a warning.
- Every other finding shows as one short row: the legs' pictures, a symbol, and a label of a few words, such as "Rise
  together" or "Share the ball". The full sentence is one tap away.
- Each finding shows once per slip. A leg it names carries only a small matching symbol.
- With everything closed, no finding shows a full sentence, and a slip shows at most three rows before a "more" control.
- No leg anywhere in the app wears a `Fair Price` badge. `Good Price` and `Rip Off` keep theirs. The reason a price is
  only fair, including "no market read yet", stays one tap away in the leg's Hit chance receipt.
- `Fair Price` stays as a name where people sort, filter, or compare by tag: the board's grouped view, the Record Book
  and market report tables, and the grading guide.
- The Record Book sorts slips by the book's cut and by whether a callout fired. Its copy never calls a build good just
  because we flagged nothing.
- Quick Picks and Finish my slip suggest the same legs they would have before this change.

**Non-goals:**

- No change to how Hit chance, Price tags, expected value, or sweat pacing are worked out. `Fair Price` stays a tag; it
  only loses its badge.
- No new construction rules, and no change to when a rule fires. Two rules change how loud they are.
- No use of a member's typed sportsbook price in the cut. `record-real-wager-odds` has to make that price trustworthy
  first.
- No target, limit, or color that says a cut is good or bad.
- No re-tuning of how suggestions are ranked.
- No change to the measured pair card on the slip screen, or to the "How chance adds up" ladder.

**Philosophy check:** this makes betting better understood and a little safer. It shows what a parlay costs, never tells
anyone to bet more, and drops the one line that cheered a ticket on. The cut is money, so it is written in dollars; Hit
chance stays a percent and stays beside every price.

## Decision

Drop the Parlay letter, show the book's cut on every ticket, add one callout only when the build has a real problem,
turn every other finding into a short picture row, and drop the `Fair Price` badge. One rule covers all four: speak up
only when there is something to say.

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
```

### After

```mermaid
flowchart LR
  LEGS["Legs"] --> COST["Book's cut<br/>(always shown)"]:::new
  LEGS --> CALL["One callout<br/>(only for a real problem)"]:::new
  LINT["Construction linter"] -->|"legs that fight"| CALL
  LINT -->|"everything else"| ROWS["Picture rows<br/>(sentence on tap)"]:::new
  ROWS --> SLIP
  COST --> SLIP["Slip, tray, suggestions"]
  CALL --> SLIP
  COST --> RB["Record Book: by cut,<br/>flagged or not"]
  CALL --> RB
  LEGS --> SCORE["Build score<br/>(ranks suggestions, never shown)"]
  classDef new stroke-width:3px
```

A replay using the `earned-price-tags` rule fires a callout on 2 of the 31 real slips, so it stays rare enough to mean
something.

This beats the obvious alternatives:

- **Move the letter cutoffs.** Rejected: a curve makes more C's, but nobody could say what a C means, and the average
  still hides the bad leg.
- **Only call out bad builds.** Rejected: most tickets would show nothing at all, and the cost of a parlay would stay
  hidden.
- **Only shorten the sentences.** Rejected: a shorter paragraph is still a paragraph, and it would still repeat under
  every leg. The pictures already say who is involved.
- **Hide findings behind one "3 notes" button.** Rejected: legs that help or hurt each other are worth seeing at a
  glance.
- **Keep a quieter gray `Fair Price` badge.** Rejected: it still takes room on every row to say nothing stands out.
- **Grade the cut itself A to F.** Rejected: the cut mostly grows with leg count, so the letter would nag people for
  liking long parlays.

**The number is an estimate, and we say so.** Some legs use a typical hold because no book quoted both sides. It also
leaves out the extra a book takes on same-game combos. So the copy always says "about", and a same-game ticket says the
real cut is probably higher.

`complexity: high` because one letter feeds the slip, suggestions, research, Record Book, losing-streak note, and market
report, and each needs its own replacement meaning while the hidden ranking score must not drift.

`risk: medium` because nothing is stored and tests cover the rules well, but copy and layout on many phone screens are
only partly covered by tests, and settled slips will read differently in the Record Book.

The glossary defines `Parlay grade`, defines `Process vs. Outcome` by its letters, and describes Yellow findings, so
those entries change. The architecture doc names the Parlay grade as an analyzer output, so that section changes too.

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

No surface prints a Parlay letter or its score. No leg wears a `Fair Price` badge; `Good Price` and `Rip Off` keep
theirs, and a fair leg's verdict sits in its Hit chance receipt. On the replayed 2026-12-29 clone the change fires a
callout on 2 of 31 checked slips and spreads them across the four cut bands 2 / 19 / 6 / 4, while suggestion output is
unchanged.

## Consequences

- **Easier:** a ticket says what it costs in dollars, so the group can compare builds without decoding a letter. The
  receipt names the costliest legs and compares against a single `-110` bet.
- **Easier:** a slip with nothing wrong says nothing. One callout, at most, replaces praise that was wrong about a
  quarter of the money going to the book.
- **Easier:** findings are one row each (pictures, symbol, short label), the sentence is a tap away, and a slip shows at
  most three rows before a `+N more` control. The same-game point now lives once, in the cut receipt.
- **Easier:** the Record Book sorts by cut band and by whether a callout fired, so a loss on an unflagged build no
  longer reads as bad luck on a "good build".
- **Easier:** `Fair Price` no longer takes room on nearly every leg, so `Good Price` and `Rip Off` stand out.
- **Harder:** the cut is an estimate. Legs without a two-way price use a typical hold, same-game discounts are left out,
  and unpriceable legs drop from the total. The copy says "about" and adds notes, but a reader can still over-trust the
  number.
- **Harder:** the hidden build score still exists for ranking only, so a maintainer must resist surfacing it.
  `ScoreParlay` and `TicketHoldPct` results did not change, and a snapshot test pins suggestion order.
- **Harder:** a Versus player sees only their own ticket's cut, callout, and rows. A finding that names another player's
  leg is dropped, so a player whose only conflict crosses tickets can get no callout after reveal.
- **Harder:** the market report's published snapshot key moves to `eval/market-eval-v5/`, and its JSON fields renamed to
  `cut_bands` and `avg_cut_pct`.
- **Revisit:** callout rarity. Two of 31 real slips is the point; if `earned-price-tags` thresholds shift and more than
  about a quarter of real slips get a callout, stop and report instead of tuning the rule here.
- **Revisit:** the short labels. The design flagged that four words can confuse more than a paragraph, and no member
  check was recorded in this change.

## Alternatives considered

- **Move the letter cutoffs.** Rejected: a curve makes more C's, but nobody could say what a C means, and an average
  still hides a bad leg.
- **Only call out bad builds.** Rejected: most tickets would show nothing, and the cost of a parlay would stay hidden.
- **Only shorten the sentences.** Rejected: a shorter paragraph is still a paragraph and still repeats under every leg.
- **Hide findings behind one "3 notes" button.** Rejected: legs that help or hurt each other are worth seeing at a
  glance.
- **Keep a quieter gray `Fair Price` badge.** Rejected: it still takes room on every row to say nothing stands out.
- **Grade the cut itself A to F, or color it.** Rejected: the cut mostly grows with leg count, so a letter or a red cut
  would nag people for liking long parlays.
- **Draw connector lines between linked legs.** Rejected: linked legs are often far apart, and a teammate's leg is not
  in the tray list.
- **Return an empty tag for a fair leg, or delete the numeric score.** Rejected: an empty tag already means "not graded"
  and board pools skip it; highlights, the optimizer, and starter bases sort by the score.
- **Use the typed sportsbook price in the cut.** Deferred: `record-real-wager-odds` has to make that price trustworthy
  first.

## Implementation notes

- The plan's cut math was right but its types were thin. `LegCost` had no listed fields, and `BookCut` and `Callout`
  lacked the receipt's comparison sentence and the row symbol kind, so all three grew in the analyzer rather than in
  templates.
- `ForViewer` alone was not enough for Versus. It keeps its any-viewer-leg lint filter, so a new
  `ReviewedSlip.ForTicket` on top of it drops findings that name another player's leg. Every Versus slip path uses it,
  before and after reveal.
- A leg whose market has no baseline hold but carries a no-vig fair reference now counts as known, which keeps
  `BookCut.Share` equal to `TicketHoldPct`.
- The design's per-code short labels collided: `one_game_pile` builds its count dynamically and `same_game_parlay` uses
  "2 in one game", so the label matches the slip.
- The design predicted cut bands of 2 / 19 / 7 / 3. The replay gave 2 / 19 / 6 / 4 because one slip at a 29.76% cut
  rounds to about $30 under the shared band rounding that matches the Record Book.
- Severity is no longer carried by color alone: `leg-link` rows always carry a screen-reader and opened-row severity
  label.
- Two pre-existing failures had to be fixed to get the gate green: an `unparam` lint error in `addScreenshotSlip`, and a
  singleflight test that released callers before they had started.
- Main split `web/tailwind/input.css` into per-component sheets mid-run, so the new leg-link and note rules moved into
  those sheets.
- `docs/concepts/analyzer.md` and `docs/concepts/slips.md` were already over their line budgets, so the budgets moved up
  rather than dropping needed detail.
- Limits a reader will hit: the cut chip hides when no leg has a known cut, a sub-dollar or negative cut reads "less
  than $1" and never says the ticket beats the book, and an ungraded leg's receipt has no Price part at all.

## Follow-ups

- Publish the v5 market report snapshot (`eval/market-eval-v5/`) through the normal deploy/report workflow before
  serving a fresh market report.
- Fix leg-link's opened leg chips: they link to `#slip-leg-{id}` even when a Co-Op teammate's leg is not in the tray
  list, so the anchor can be missing. Either resolve an owner-scoped anchor or drop the link on that surface.
- Decide what a revealed Versus ticket should show when a player's only problem crosses tickets, since `ForTicket` drops
  it today.
- Show the short finding labels to two members and ask what each one means; change any label that reads as a tip or a
  puzzle.
- Rename `CatalogParlay` and the guide view field `.Parlay`, which still carry the old grade name while holding the cut
  and callout rows.
- Fold the typed sportsbook price into the cut once `record-real-wager-odds` lands, and re-measure the callout rate.
- If `price-tag-badge-explainer` lands, its `Fair Price` explainer is now needed only on the Record Book and market
  report tables, so its proposal needs that edit.
