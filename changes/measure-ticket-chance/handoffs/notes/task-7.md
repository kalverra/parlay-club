# Task 7 note

## Done

- Added the CLI `TICKET CALIBRATION` section after `PARLAY GRADES`, printing all six lean/size rows with same-game, cross-game, excess gaps and 95% intervals, plus a second table for the 30 chance buckets. Missing intervals print `too few`.
- Added `TestWriteTicketCalibration` and extended the text/JSON report test to cover the new section's placement and fields.
- Added a ticket calibration bullet to `docs/concepts/analyzer.md` and trimmed the pair bullet to stay within the body line budget (335 body lines).
- Ran the production clone snapshot: 20.05s, 1,248,097 bytes (~1.2 MB), 2,504 estimates from 2,915 seen archetypes, 64,438 canonical legs and 59,316 settled legs.
- Done-when numbers on the clone: two-leg all-Under same-game gap +7.2% (95% CI +3.6% to +10.8%), cross-game gap +7.0% (+2.3% to +11.8%), excess +0.2% (-2.6% to +3.0%). Receiving yards over with the same player's receptions over: raw lift +15.37%, shrunk lift +15.29% (95% CI +14.20% to +16.37%). No player prop counted twice in a game: loader duplicate tests pass and the canonical leg count matches the phase-1 merged total.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 4 can read `Report.TicketCalibration` directly; the CLI renders rows as `lean/size` (`over/2-3`, etc.) and buckets under `TICKET CALIBRATION CHANCE BUCKETS`.
- `docs/concepts/analyzer.md` is now 335 body lines, leaving 5 lines before the 340-line budget.
- The snapshot and text report both ran cleanly against the clone; snapshot output is ~1.25 MB, well under the 3 MB report risk threshold.

## Commit

feat(eval): print ticket calibration report

Practice tickets now show up in the text audit so a reader can see whether same-game tickets miss by more than the cross-game control.
