# Phase 3: Phase 3: Show where a short slip is headed

## Done

### Task 6: Add `slips.TargetLegs` and use it for the "x/y Picks" label; add `analyzer.OnPace` and `OnPaceFor` with the geometric-mean projection and band lines; pass `target` into `analyzerView` from the slip page and the tray; render the on-pace chip and drawer line; cover the 3-of-6, at-target, one-leg, and 3-of-8 cases and the phone-width check. Add **On pace** to `GLOSSARY.md`.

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

### Task 7: Docs: describe the on-pace chip in `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

- Added an **On pace** paragraph to `docs/concepts/slips.md` that names the chip on the slip glance card and pick tray,
  the full line in the Build Grade drawer, the target (`slips.TargetLegs`), the geometric-mean projection, and the three
  cases where it hides.
- Mentioned the on-pace chip beside the Reach chip in the pick tray description.
- Extended the glance-card bullet in `docs/concepts/analyzer.md` to say the chip hides on a full slip, a slip with no
  Reach, and a slip with no graded leg.

## Deviations

### Task 6

- The design listed `OnPaceKey` and `OnPaceLine` on `GradeView`. The chip needs a short string the full line cannot
  supply, so `GradeView` also carries `OnPaceChip`; the design's field list was corrected in place.

## Open issues

### Task 6

- `OnPaceFor` subtracts `legsOnSlip` (every leg, including thin ones) from the target while dividing by only the graded
  legs. A slip with thin legs therefore projects as if the missing slots were ungraded rather than filled at the graded
  legs' rate. This follows the design, but a future pass may want to project over the graded subset only.
- Projections below 0.1% inherit `parlay.FormatChance`'s `<0.1%` text, so a 3-of-8 slip at 7% reads "about <0.1% at 8
  legs." It is honest but reads oddly next to "about".
- On-pace needs a Reach, so thin slips and any v1-graded slip show no chip. That is intended and untested end to end.

### Task 7

- `rumdl check` still reports whole-file paragraph-normalization (MD013) warnings across both docs, including the new
  slips paragraph. They predate this change, `good-vibes docs lint` passes, and no verify check runs rumdl.
- `docs/concepts/slips.md` sits at 639 body lines against its 640 budget. Adding another paragraph means compacting
  something else first.

## Next-phase notes

### Task 6

- Phase 4's banned-phrase test should include `OnPace.Line` alongside `LegFit.TicketLine`, role reasons, and the cap
  line; the on-pace jokes are `onPaceJoke*` constants in `internal/analyzer/on_pace.go`.
- Keep `data-on-pace-chip` and `data-on-pace-line` in the templates; `TestSlipPanelAndTrayShowOnPaceForAShortSlip`
  depends on both.
- Any new `analyzerView` caller passes `0` as the target to skip the projection; only the slip page and tray compute it
  with `slips.TargetLegs`.

### Task 7

- Phase 4's banned-phrase test should cover `OnPace.Line`; the docs quote the Lottery line, so any copy change touches
  both concept docs.
- Keep the chip examples aligned with `analyzer.OnPaceFor` and `web.onPaceChip`, including the `· 0.5% at 6` shape.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/on_pace.go`
- `internal/analyzer/on_pace_test.go`
- `internal/slips/slips.go`
- `internal/slips/slips_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/pick.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: test 1.1s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
