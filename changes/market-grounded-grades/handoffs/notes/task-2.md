## Done

- Replaced leg and slip `Price & Vig` math with `evToPriceScore(ev, cfg)` over `V2Config.PriceCurveAnchors` against `FairRef.Prob`, feeding `FairRef.Prob` into the copula (`estimateSlipJoint`) and taking the n-th root of `jointFair * combinedDecimal` for slip `perLegEquivEV`.
- Removed `ParlayFreeLegs` / `ParlayVigDragStep`, the `"Compounding N legs"` stability deduction, slip-level chalk drag (`chalkCount > 1` deductions and `ruleChalkDrag`), `PillLegBloat` / `PillHeavyChalk` slip pills, and the leg-count-only cleanup nudge.
- Exposed `TicketHoldPct` on `SlipGrade` and rendered it solely inside the drawer's Market Reality box as neutral text (`"Book's cut on the whole ticket: ~N%"`), never on the glance card.
- Wired `ThinData` and `ThinReason` into `GradeView`, `build-grade-l1`, and `research_bet.html` to render the neutral `"Not enough data to grade"` pill and the slip-level thin message (`"Not enough data to grade the whole ticket"`).
- Added `TestV2_LegCountNeutralAndTicketHold`, `TestV2_SGPUndercutScoresLowerThanCrossGame`, and `TestGradeView_TicketHoldAndThinDataRendering`, and updated affected v2/board/eval test expectations.

## Deviations

`PriceCurveAnchors` includes `{0.08, 100}` and `{0.05, 96}` above `{0.02, 92}` so that strong +EV legs still reach A (85+) while the four-pillar weighted rollup remains active ahead of Phase 2.

## Open issues

`EngineV2` still uses the four-pillar weighted rollup until the next task replaces it with `evToPriceScore` + explained script/risk factors.

## Next-phase notes

`V2Config.PriceCurveAnchors` already holds the design's exact anchor points from `+2% -> 92` down to `-25% -> 42`; once the four-pillar rollup is removed, `+2%` and above can cap at `92` if desired.
