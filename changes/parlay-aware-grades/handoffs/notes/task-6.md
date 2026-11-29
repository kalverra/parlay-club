# Task 6 notes

## Done

- Added `slips.TargetLegs(members, legsPerMember, legsOnSlip)` and used it for the whole-ticket "x/y Picks" label, so
  a four-member, two-leg slip with three picks reads `3/8 Picks`.
- Added `analyzer.OnPace` and `analyzer.OnPaceFor`: the projection takes the geometric mean of the calibrated joint
  across graded legs, raises it to the target, and bands the result through `ReachFor`. It returns false with no Reach,
  at or past the target, or with no graded leg.
- Passed the target into `analyzerView` from the slip page and the pick tray; `GradeView` now carries `OnPaceKey`,
  `OnPaceChip`, and `OnPaceLine`. The glance card and tray show the muted chip after the Reach chip, and the drawer
  shows the full line under the Reach bar.
- Tests cover 3-of-6 (Lottery at ~0.5%), at-target and backwards targets, a one-leg 52% slip projected to eight legs,
  the 3-of-8 projection and `3/8 Picks` label, every band's line copy, and the phone-width wrap on the grade chip row.
- Added **On pace** to `GLOSSARY.md` and described the chip, drawer line, fields, and empty cases in
  `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

## Deviations

- The design listed `OnPaceKey` and `OnPaceLine` on `GradeView`. The chip needs a short string the full line cannot
  supply, so `GradeView` also carries `OnPaceChip`; the design's field list was corrected in place.

## Open issues

- `OnPaceFor` subtracts `legsOnSlip` (every leg, including thin ones) from the target while dividing by only the graded
  legs. A slip with thin legs therefore projects as if the missing slots were ungraded rather than filled at the graded
  legs' rate. This follows the design, but a future pass may want to project over the graded subset only.
- Projections below 0.1% inherit `parlay.FormatChance`'s `<0.1%` text, so a 3-of-8 slip at 7% reads "about <0.1% at 8
  legs." It is honest but reads oddly next to "about".
- On-pace needs a Reach, so thin slips and any v1-graded slip show no chip. That is intended and untested end to end.

## Next-phase notes

- Phase 4's banned-phrase test should include `OnPace.Line` alongside `LegFit.TicketLine`, role reasons, and the cap
  line; the on-pace jokes are `onPaceJoke*` constants in `internal/analyzer/on_pace.go`.
- Keep `data-on-pace-chip` and `data-on-pace-line` in the templates; `TestSlipPanelAndTrayShowOnPaceForAShortSlip`
  depends on both.
- Any new `analyzerView` caller passes `0` as the target to skip the projection; only the slip page and tray compute it
  with `slips.TargetLegs`.

## Commit

Show where a short slip is headed

A slip with half its picks in gave no read on what its final shape would be. Projecting the calibrated joint to the
full member quota puts the expected Reach band next to the current one, and sharing `TargetLegs` keeps the "x/y Picks"
label honest when quotas shrink.
