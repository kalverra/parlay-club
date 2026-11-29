---
id: adr-parlay-aware-grades
title: Grade slips and legs for the parlay they are
type: decision
summary: Let Reach cap the letter a slip shows while the build grade keeps grading price, show where a short slip is headed, and let the copy roast the bet.
area: analyzer
touched:
    - AGENTS.md
    - GLOSSARY.md
    - internal/analyzer
    - internal/board
    - internal/parlay
    - internal/slips
    - internal/web
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - glossary
    - odds-math
    - record-book
    - slips
closed: "2026-11-29"
---

# Grade slips and legs for the parlay they are

## Context

A slip's letter today is a price grade per leg. The price pillar takes the Nth root of the ticket's joint edge before
scoring, so a long ticket with the same per-leg edge scores the same as a short one. Reach is display-only. On the Week
12 slate, a six-leg ticket graded **A 91** with a **4.8%** chance to hit and a **22.9×** payout. A two-leg ticket graded
**A 85** with a **54%** chance. One letter apart, completely different shots.

Leg fit has a smaller version of the same gap. It knows the leg's payout lift and its chance to hit given the rest of
the slip, but it never puts those next to the ticket. It says a -1000 leg "adds 1.10×" without saying "to a 22.9×
ticket." A slip one leg into a planned six shows nothing about where it is headed.

The copy is also soft on purpose. Roles and descriptors were written never to sting ("Passenger", "Odd one out"). The
group wants the app to talk like the friend who calls a bad ticket a bad ticket.

```mermaid
flowchart LR
  LEGS[legs and odds] --> PRICE[ticket price vs. fair]
  LEGS --> JOINT[joint hit chance]
  PRICE -->|"Nth root, size divided out"| LETTER[slip letter]
  JOINT -.->|"label only"| REACH[Reach chip]
  LETTER --> CARD[glance card]
  LETTER --> PVO[Process vs. Outcome, evals, Record Book]
  REACH --> CARD
  FIT[leg fit] -.->|"lift only, no ticket context"| CARD
```

The leg-fit ADR left this open ("whether reach should also cap the letter past some point"). It rejected a cap because
it would bring back a leg-count penalty, which `adr-market-grounded-grades` removed ("Leg count never moves the
letter"). That worry is real: eight -110 legs land near 0.4%, so a cap keyed to chance will hit most real
four-friends-by-two-legs tickets. This proposal takes that trade on purpose and keeps the price grade intact where it
matters.

## Goals and non-goals

The group sets the slip size up front, so the app knows roughly what ticket it is building. The letter people see should
answer "is this a good ticket of this size?"

**Goals:**

- **The slip letter people see names the shot.** A ticket under 10% to hit cannot show an A. A ticket under 2% cannot
  show a B.
- **The build grade keeps meaning price and script.** Process vs. Outcome, the evals, the Record Book, and anything else
  that reads the letter as a price judgement keep reading the uncapped build grade. A fair lottery ticket that loses is
  a Tough Beat, not a Book Donation.
- **Capped tickets still rank.** Two lottery tickets that are built differently show different scores inside the capped
  band. The cap squeezes the score; it does not flatten it.
- **Leg fit speaks the ticket's language.** A fit says what the leg adds to this ticket's payout, as a share of it, and
  what the ticket's chance would be without it.
- **Short slips show where they are headed.** While a slip is short of its target size, it shows an "on pace for" line
  next to Reach. The line never moves a letter.
- **The copy can be mean and funny.** Role tags, capped descriptors, the cap line, and the on-pace line roast the bet.
  "Dead weight", "Scratch-Off", "a scratch-off with extra steps."
- **Advice, never a block.** Every pick stays allowed and every slip stays buildable.

**Non-goals:**

- Changing the fair reference, the per-leg price curve, the Reach bands, or the leg fit letter.
- Penalizing a leg for slip size. An anchor keeps a long ticket alive; it should not lose its fit for being on one.
- Capping slip size or blocking a pick.
- Guessing the legs not yet picked. The on-pace line is a projection, labeled as one.
- A new target-size field. Slip members × legs per member covers it; add a field only if groups ask.
- +EV lectures. Mean is fine; preachy is not. Jokes are about the bet and the build, never about anything outside it.
- Rewriting Process vs. Outcome labels or the Record Book's tone. That can follow if the roast copy lands.

## Decision

Keep the build grade as the price-and-script score, and add a reach-capped letter on top that every slip display shows.
Give fit its ticket context, show a short slip's pace, and loosen the tone rule so the copy can roast.

### Before

```mermaid
flowchart LR
  PRICE[price + script] --> BUILD[build grade]
  BUILD --> PILL[slip pill]
  BUILD --> PVO[Process vs. Outcome, evals, Record Book]
  JOINT[joint chance] --> REACH[Reach chip]
  FIT[leg fit: lift, cond. chance] --> DRAWER[drawer]
```

### After

```mermaid
flowchart LR
  PRICE[price + script] --> BUILD[build grade]
  BUILD --> PVO[Process vs. Outcome, evals, Record Book]
  JOINT[joint chance] --> REACH[Reach band]
  BUILD --> CAP[reach cap: squeeze into B or C]:::new
  REACH --> CAP
  CAP --> PILL[slip pill + roast line]
  TARGET[members × legs per member]:::new --> PACE[on-pace line]:::new
  JOINT --> PACE
  PACE --> PILL
  FIT[leg fit] --> CTX[ticket share + without-it chance]:::new
  CTX --> DRAWER[drawer]
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

**Reach cap.** A Long shot shows at most a B and a Lottery ticket at most a C. Realistic and Fun shot keep the letter
they earn. The cap squeezes the score instead of clamping it: a score above the capped band's floor is scaled into that
band, so a better-built lottery ticket still shows a higher C than a worse one. A capped slip shows a roast descriptor
and one line naming the cap and the chance. The build grade underneath does not change.

**Fit context.** Each fit gains the ticket's payout share it carries and the ticket's chance without it: "Adds 1.10× to
a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%." The fit letter and role rules stay as they are.

**On-pace line.** The target is slip members × legs per member, never below the legs already on the slip. While short,
the app projects the current per-leg chance (the geometric mean of the joint) out to the target: "On pace for a Lottery
ticket: about 0.5% at 6 legs." It works for a one-leg slip, which keeps its standalone letter.

**Tone.** The product rule changes from friendly to funny: heads-ups can roast the bet, name the build's problem
bluntly, and use the owner's name the way fit reasons already do. Role keys stay; labels get sharper.

**Why this way.** Two scores keep every price-based consumer honest while the slip pill tells the truth about the shot.
A squeeze beats a clamp because most real tickets are lottery tickets, and a clamp would show them all as the same C.
Reach-keyed capping beats a per-leg drag because six heavy favorites still show an A. Folding hit chance into the build
score would corrupt Process vs. Outcome and eval calibration, which is the exact break this design avoids.

**This reverses a rule on purpose.** `adr-market-grounded-grades` said leg count never moves the letter, and
`adr-leg-fit-grades` rejected a reach cap for that reason. For coin-flip legs the chance is the count, so the shown
letter now falls as -110 legs pile up. The build grade still follows the old rule; only the shown letter breaks it.

**Complexity: medium.** The cap math is local, but a worker has to keep two letters straight across the analyzer, the
web views, highlights, and the evals, and route the target size from the slip store into the view without touching the
grading engine interface.

**Risk: medium.** The shown letter changes on almost every multi-leg slip, and the roast copy is checked only by
template tests and review. The price consumers are protected by keeping their field unchanged, which existing eval and
record tests already cover.

**Glossary.** Reach stops being display-only and Build grade now sits under a reach-capped shown letter, so both entries
change. Leg role's label list changes. The change coins **Reach cap** and **On pace**. AGENTS.md's product rule on tone
changes from friendly to funny.

**Alternatives considered:**

- **Cap the build grade itself.** Rejected: Process vs. Outcome would call a fair lottery ticket a "Steep price", the
  evals would bucket +EV long tickets as C, and the descriptor would blame vig for a long shot.
- **Clamp to the top of the capped band.** Rejected: every lottery ticket would show the same C 72, and the letter would
  stop telling the group's real tickets apart.
- **Keep Reach as a label and add a payout chip.** Rejected as the only fix: an A beside "4.8% to hit" still contradicts
  itself.
- **Per-leg drag past three legs.** Rejected: it is the old `parlay_drag` by another name and punishes anchors.
- **Let the on-pace projection cap the letter.** Rejected: it would grade legs nobody has picked.
- **Keep the soft tone.** Rejected: the group asked for it to sting.

## Overview

A slip now carries two letters. `SlipGrade.Letter` and `Score` stay the build grade — the price-and-script reading that
evals, the Record Book, and Process vs. Outcome consume — while `SlipGrade.Capped` holds a reach-capped shown letter
with `ShownLetter()` as the display accessor. Every slip surface reads the shown letter. Leg fit gained the ticket's
payout context, and an open short slip projects where it is headed.

```mermaid
flowchart LR
  subgraph analyzer
    EV[V2Engine.EvaluateSlip] --> BUILD[build grade<br/>Letter · Score · Diagnostics]
    BUILD --> CAP[applyReachCap<br/>squeeze into B or C]
    CAP --> SHOWN[Capped · ShownLetter]
    EV --> FIT[LegFit]
    FIT --> CTX[PayoutShare · WithoutProb · TicketLine]
    EV --> PACE[OnPaceFor<br/>geometric-mean projection]
  end
  subgraph web
    TARGET[slips.TargetLegs<br/>members × legs per member] --> AV[analyzerView]
    SHOWN --> AV
    CTX --> AV
    PACE --> AV
    AV --> CARD[glance card + tray<br/>capped pill · Reach chip · on-pace chip]
    AV --> DRAWER[drawer<br/>cap row · ticket line · on-pace line]
  end
  subgraph price_readers [price readers, unchanged]
    BUILD --> EVAL[eval bands + calibration]
    BUILD --> RB[Record Book + Process vs. Outcome]
  end
  SHOWN --> HL[board combo highlight]
```

The target size is read only in the web layer, so `GradingEngine.EvaluateSlip` never sees a display-only number. On-pace
only appears while the slip is open. `parlay.FormatChance` is the one chance formatter for chips, cap lines, ticket
lines, and on-pace copy.

## Consequences

- **Easier:** Two scores keep every price-based consumer honest without touching it. Evals, calibration, the Record
  Book, and Process vs. Outcome needed no edits, and any display surface someone forgets fails toward a kinder letter,
  not a wrong price.
- **Easier:** One accessor (`ShownLetter`), one formatter (`parlay.FormatChance`), and one tone test
  (`TestRoastCopyNeverLectures`) cover the new display surfaces, so a copy change updates one place.
- **Easier:** The on-pace projection is a pure function over the finished grade. Research, highlights, and evals can
  never see a target or a pace line.
- **Harder:** Maintainers now keep two letters straight. A new reader has to decide whether it wants price or
  presentation, and the field names alone do not force that choice.
- **Harder:** Most real multi-leg tickets now show a C, because eight -110 legs land in Lottery. That is the point, but
  it changes how almost every slip in the app reads.
- **Harder:** The 10% and 2% cap edges are cliffs. A line move or SGP hold can flip an A 91 to a B 80 on re-render,
  since grades are not persisted and there is no hysteresis.
- **Revisit:** Whether the group likes seeing C on nearly every long ticket. The fix is a band constant, not a
  redesign.
- **Revisit:** The Record Book showing the build letter while the pre-kickoff card showed the capped one. A slip graded
  C before kickoff shows A after it loses.
- **Revisit:** The drawer header still says "Slip build grade" above a letter Reach may have capped.

## Alternatives considered

- **Cap the build grade itself.** Rejected: Process vs. Outcome would call a fair lottery ticket a "Steep price", the
  evals would bucket +EV long tickets as C, and the descriptor would blame vig for a long shot.
- **Clamp the shown score to the top of the capped band.** Rejected: every lottery ticket would show the same C 72, and
  the letter would stop telling the group's real tickets apart. The linear squeeze keeps order.
- **Fold the capped letter into `Letter` and add `BuildLetter`.** Rejected: every price reader would have to move, and
  any forgotten reader would silently get the wrong meaning. Leaving `Letter` alone fails safe.
- **Keep Reach as a label and add a payout chip.** Rejected as the only fix: an A beside "4.8% to hit" still
  contradicts itself.
- **Per-leg drag past three legs.** Rejected: it is the old `parlay_drag` by another name and punishes anchors for
  keeping a long ticket alive.
- **Let the on-pace projection cap the letter.** Rejected: it would grade legs nobody has picked yet.
- **Pass the target into `EvaluateSlip`.** Rejected: it changes the `GradingEngine` interface, the eval rubric engine,
  and every caller for a display-only number.
- **Build the cap and on-pace copy in `web`.** Rejected: the leg fit already keeps its copy in the analyzer, and
  splitting roast copy across packages makes the banned-phrase test harder to keep whole.
- **Keep the soft role labels and reasons.** Rejected: the group asked for the copy to sting.

## Implementation notes

- The design's "+900 one-leg slip at ~9% keeps an A build and shows B" cannot happen through the engine: at +900 and 9%
  the price build is a C, and the fair chance that builds an A at +900 is above the 10% Fun shot edge. The engine test
  uses +1200 at 9%, and the direct cap table covers an A 91 at 9%.
- The design put the cap row in `Grade.Factors`. A v2 slip drawer renders pillar rows, not factor rows, so the cap would
  never have shown. `GradeView` gained `CapLine` and `CapDeltaText`, and the template renders a dedicated
  `data-diag-row="reach_cap"` row above Slip Diagnostics.
- Fit context is filled after `buildMultiLegSlipGrade`, not right after `attachLegFits`, because `CalibratedProb` and
  `EstTicketDec` do not exist until the slip grade is built.
- The same-game ticket line reads "to a ticket of about 22.9×" rather than the design's shorter phrasing, so the
  sentence stays grammatical while naming the estimate. `CorrTaxPct > 0` is the same-game signal.
- The cap runs after every danger and warn cap and is set only when Reach actually lowers the score. A capped score
  therefore always comes from a build score above the band floor, and D and F never come from a cap, so only A, B, and C
  band copy mentions it.
- Limits a user will hit: thin slips and v1-graded slips show no ticket line and no on-pace chip because they have no
  `Reach`. On-pace disappears on a locked or settled slip, which is intended. A same-game estimate that rounds its
  correlation tax to zero would drop the "about" qualifier from the ticket line.
- Limits a maintainer will hit: `Capped` is not a `GradeFactor`, so eval factor stats and price calibration never see it
  (intended). `docs/concepts/slips.md` sits one body line under its `max_lines` budget and `docs/concepts/analyzer.md`
  has little headroom left; both limits predate this change.
- Both docs quote the -1000 fixture numbers (1.10× lift, 9% share, 5.3% without it, 4.8% on the ticket). If the line's
  copy changes, update both examples.

## Follow-ups

- Rename the drawer header from "Slip build grade" to a label that stays true under a cap, such as "Slip grade", and
  keep the Reach cap row as the explanation.
- Show both the pre-kickoff shown letter and the build letter in the Record Book and Process vs. Outcome so a capped
  slip cannot read C before kickoff and A after.
- Project on-pace over the graded legs only, or fill thin-leg slots at the graded rate, instead of subtracting every leg
  on the slip from the target.
- Fix the on-pace copy for sub-0.1% projections, where "about <0.1% at 8 legs" reads oddly beside "about".
- Compact `docs/concepts/slips.md` so it has room to grow beyond its one remaining line under the `max_lines` budget,
  then clear the pre-existing `rumdl` MD013 paragraph warnings in the analyzer and slips docs.
- Revisit the 10% and 2% cap edges if line movement flips letters too often; a persisted grade snapshot or a small
  hysteresis band would settle it, at the cost of a new store field.
