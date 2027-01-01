---
slug: record-real-wager-odds
status: implemented
created: "2026-12-30"
summary: Record the price a member's book showed, or that they do not know it, and capture the straight-math baseline when the wager is saved so the same-game cut cannot drift.
accepted_by:
    - adam
accepted_at: "2026-12-30T20:04:45Z"
area: slips
complexity: medium
risk: medium
---

# Record the book's real ticket odds, not ours

## Context

When a member has no saved wager yet, **My wager** fills the odds field with our own straight combined odds for their
book. The slip finalize decision chose that on purpose, so logging a bet took no typing. The cost is that a member who
saves without typing the price their book showed stores our number as if it were their bet.

Measured on the 2026-12-29 production backup: 28 wagers on 27 slips picked between November 22 and December 29, 24 of
them same-game. Eleven of the 28 (8 of the 24 same-game ones) store a price exactly equal to our straight math, so they
say nothing about what the book charged. Eleven is a floor: a few more sit within 5% of straight math on same-game
tickets, which is what our prefill looks like once a quote has moved. The saved price also drives each member's personal
Dollar P/L and bankroll balance, so a member's own record can carry a number they never saw at a book. On a same-game
win that number is too high.

The 16 same-game wagers with a typed price cut between −32.9% and +47.0% against straight math, which is too wide to
use. Every same-game ticket with a negative cut also logged a boost, and removing the boost flips all three positive,
which suggests the boosted price was typed where the base price belonged. The four clean tickets (typed, no boost, all
legs in one game) cut 24.4% to 47.0%. One member logged 27 of the 28, so none of this says what a typical member does.

Two more problems sit behind the dialog:

- **The comparison drifts.** The same-game haircut receipt rebuilds its straight-math baseline from current quotes every
  time the dialog opens, so the cut shown for a saved wager can change as quotes move.
- **The baseline changes meaning without saying so.** A leg the book has no quote for falls back to the price stored
  when the leg was picked, maybe from another book. Once a week settles, its odds rows are pruned, so every leg falls
  back. The receipt still says the book trimmed the ticket.

The new placement snapshots do not close this. They keep each leg's quote from the member's home book when they mark a
slip placed, which may not be the book on the wager, and an unmatched leg falls back there too.

Why now: these wagers are the only ground truth we have for what books charge on same-game parlays, and at least four in
ten are ours rather than the book's. Every week we wait adds more rows nobody can sort out later.

## Goals and non-goals

**Goals:**

- A wager saved as a bet carries the price the member's book showed. Our straight math may appear in the dialog as a
  reference, never as the value that gets saved for them.
- A member who does not know the price can say so in one tap, and that wager is saved as "price unknown" instead of
  filled with our number. They can add the price later.
- An unknown price never turns into invented money. A loss still counts in full, because the stake is known. A win
  counts as $0 until the price is added, and the Record Book and bankroll say a win is waiting on its price.
- Base price and boost are unambiguous: the odds field asks for the price before any boost, and a boosted ticket priced
  above straight math gets a friendly "is that the boosted price?" before it is saved.
- The straight-math baseline behind the same-game cut is captured when the wager is saved, and only when the wager's own
  book quoted every leg at the slip's line.
- A wager whose price or baseline we cannot vouch for makes no haircut claim. Fewer receipts is the accepted price of
  honest ones.
- Existing wagers keep their price, their P/L, and their place in every total. They are marked as saved before we asked,
  and they stop making haircut claims until someone enters a different price.
- Stake, book, and boost still fill themselves in, so logging a bet costs one typed number or one tap.

**Non-goals:**

- No pre-placement same-game price estimate and no fitted book margin.
- No change to Parlay grade, Price tag, the receipt's tone, or its 2% cut threshold.
- No backfill or reinterpretation of past wagers.
- No new provider calls, scheduled jobs, or credit spend.
- No change to how P/L is computed for any wager with a price. The only new rule is the one for unknown prices.
- No change to what straight math, the combined chance, or the payout preview show anywhere else.
- No check that a typed price is true. We ask clearly and trust the answer.

**Philosophy check:** it makes the record honest and the same-game tax visible without pushing anyone to bet more, and
it cannot read as an edge. Counting an unpriced win as $0 can understate a member's record, which is the safer way to be
wrong, and the note beside it says how to fix it. "Price unknown" has to read plainly on a phone, and the form never
blocks or scolds someone who picks it. Every price still shows its chance as a percent.

## Decision

Record the price the book showed, or record that we do not know it, and capture the comparison basis when the wager is
saved.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    OPEN["Member opens My wager"] --> PREFILL["Odds field prefilled<br/>with our straight math"]
    PREFILL --> ROW["Saved wager<br/>odds, boost, book"]
    ROW --> PL["Personal P/L and Record Book"]
    ROW --> RECEIPT["Same-game haircut receipt<br/>baseline rebuilt on every view"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    ASK["Odds field asks for the book's price<br/>our math shown as a reference (changed)"]
    OPEN["Member opens My wager"] --> ASK
    ASK --> ROW["Saved wager<br/>book's base price, boost kept separate,<br/>baseline captured (changed)"]
    ASK --> UNKNOWN["Saved as price unknown (new)"]
    ROW --> PL["Personal P/L, bankroll, Record Book"]
    ROW --> RECEIPT["Same-game haircut receipt<br/>reads the captured baseline (changed)"]
    UNKNOWN -->|"loss counts, win waits at $0"| PL
    UNKNOWN -.->|"member adds the price later"| ROW
  end
```

This beats the obvious alternatives:

- **Leave the prefill and treat equal-to-straight rows as noise.** Rejected: half the data is ours, no one can tell
  which rows are real, and a member's own P/L carries a number they never saw.
- **Drop the prefill with no escape hatch.** Rejected: a member who does not remember the price would type a guess or
  skip logging entirely. A "price unknown" wager keeps the log usable and keeps guesses out of any measurement.
- **Keep our price for unknown wagers and label it an estimate.** Rejected: books pay well under straight math on
  same-game tickets, so the estimate would inflate exactly the wins members are proudest of.
- **Leave unknown wagers out of P/L entirely.** Rejected: that drops real losses too, and a record that forgets losses
  flatters the member.
- **Keep rebuilding the baseline on every view.** Rejected: quotes move, and a settled week prunes the rows it reads.
- **Build the baseline from the placement snapshots.** Rejected: they follow the member's home book rather than the
  wager's book, and they do not exist for a wager saved before the slip is placed.
- **Ask a provider for a same-game price.** Rejected: neither odds feed prices an NFL same-game parlay with spread or
  total legs, and measuring what members actually paid is cheaper than modelling it.

`complexity: medium` because the change spans the wager dialog, the stored wager record, the receipt's comparison basis,
the Record Book, and the bankroll, and it needs one rule for "price unknown" that every one of them agrees on.
`risk: medium` because a mistake touches stored rows and the number behind each member's personal P/L (an unpriced win
scored as a loss would be the worst one), and dialog behavior is only partly covered by handler tests. Existing prices
stay untouched, new stored fields get safe defaults, and the unknown state is explicit rather than inferred.

This reverses one piece of the slip finalize decision, the prefilled odds, and keeps the rest of its zero-typing form.
It does not amend the SGP guardrails ADR. It makes the receipt's input trustworthy, which that decision assumed.
