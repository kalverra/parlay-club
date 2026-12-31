---
slug: ticket-cost-callouts
status: implementing
created: "2026-12-31"
summary: The Parlay grade letter goes away; tickets show about how much the book keeps, one callout at most, and findings as short picture rows, and legs stop wearing a Fair Price badge.
accepted_by:
    - adam
accepted_at: "2026-12-31T16:58:18Z"
depends_on:
    - earned-price-tags
area: analyzer
amends:
    - glossary
    - architecture
complexity: high
risk: medium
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
