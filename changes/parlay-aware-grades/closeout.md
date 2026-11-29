# Close-out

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
