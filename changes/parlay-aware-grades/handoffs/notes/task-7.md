## Done

- Added an **On pace** paragraph to `docs/concepts/slips.md` that names the chip on the slip glance card and pick tray,
  the full line in the Build Grade drawer, the target (`slips.TargetLegs`), the geometric-mean projection, and the three
  cases where it hides.
- Mentioned the on-pace chip beside the Reach chip in the pick tray description.
- Extended the glance-card bullet in `docs/concepts/analyzer.md` to say the chip hides on a full slip, a slip with no
  Reach, and a slip with no graded leg.

## Deviations

None.

## Open issues

- `rumdl check` still reports whole-file paragraph-normalization (MD013) warnings across both docs, including the new
  slips paragraph. They predate this change, `good-vibes docs lint` passes, and no verify check runs rumdl.
- `docs/concepts/slips.md` sits at 639 body lines against its 640 budget. Adding another paragraph means compacting
  something else first.

## Next-phase notes

- Phase 4's banned-phrase test should cover `OnPace.Line`; the docs quote the Lottery line, so any copy change touches
  both concept docs.
- Keep the chip examples aligned with `analyzer.OnPaceFor` and `web.onPaceChip`, including the `· 0.5% at 6` shape.

## Commit

Describe the on-pace chip in the slip docs

The slip panel and pick tray now project a short slip's band, but the concept docs named only the Reach chip. Explain
where the chip sits, how the projection reaches the target, and when it hides so readers can connect the card to the
analyzer rules.
