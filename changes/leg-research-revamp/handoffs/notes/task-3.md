## Done

- Updated `docs/concepts/slips.md` to remove the four pick-board suggestion badge definitions (`Smash matchup`, `Fits slip`, `Role bump`, `High volume`), the `?` badges bubble note, and the `Fits slip` selection-identity reference, while noting `ApplySignals` populates `Row.ComboWarning`.
- Updated `docs/concepts/docs-hub.md` to remove `badges` from the summary, update the Overview section count to six (`#sys-badges` removed), and remove `#suggestions` and the `Pick-board badges` help-bubble row.
- Updated `docs/reference/routes.md` to remove `?signal=`, the `signal` query parameter row, board badge card text, `#sys-badges`, and `#suggestions`, update `sort=matchup` to reference opposing defense EPA rank only, and remove the obsolete `budget` front-matter override so `good-vibes docs lint` passes with 0 errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can add the inline preview (`GET /research/bet/preview`), shared `BetLineStory` builder, and consolidated `research_bet.html` layout and update `docs/` for those endpoints and layouts.

## Commit

Update docs to drop suggestion badges and signal filter

Keep the living concept and reference docs aligned with the removal of priced-in pick-board badges and the explorer signal filter in Phase 1. Removing the obsolete `#suggestions` and `?signal=` sections also clears the `good-vibes docs lint` budget override check on `docs/reference/routes.md`.
