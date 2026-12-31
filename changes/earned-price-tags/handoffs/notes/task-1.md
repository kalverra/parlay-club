## Done

- Split the hold row so measured two-way hold stays `hold_drag` (same points) and the baseline guess becomes `hold_drag_est` with impact 0 and a detail that calls it a guess and says it does not move the tag; `baselineHold` and `LegHold` are unchanged.
- `ValueGrade.Facts()` now returns moving rows sorted by absolute impact first, then informational rows in original order, capped at three, so a leg can show both `hold_drag_est` and `price_thin`.
- Updated analyzer tests for measured vs. estimated rows, zero-impact score invariant, and `Facts()` ordering, both info rows, and the three-row cap.
- Updated existing board, research, and web test expectations that depended on estimated hold moving the score or tag.

## Deviations

None from the design. Note that Catalog still has only the old `hold_drag` entry; the new `hold_drag_est` catalog row and section rule are left for Task 2 as the design specifies.

## Open issues

- In the web Signals fixtures, the estimated-hold PASS_YDS leg now lands in `Good Price`, so the `Good Price` tab count temporarily rises from 3 to 4 until Task 2's evidence rule moves it to `Fair Price`.
- The board explorer fixture has no market quotes, so every graded row now scores 90 and reads `Good Price`; Task 2 should give it measured quotes or update its pool tests for the evidence rule.
- The slump nudge test's high-hold prop fixture moved to odds -450 so the slip still grades C and still exercises the vig-drag nudge after the leg average rose.
- The research best-fits ordering now places the estimated-hold AnytimeTD card ahead of the unquoted spread card; Task 2's evidence rule will likely change that ordering again.

## Next-phase notes

- Task 2 should add the `hold_drag_est` catalog entry (points `0`) and update the `value_grade` and `hold_drag` catalog rules.
- The evidence rule in Task 2 should reduce the temporary `Good Price` counts in the Signals and board fixtures back to their intended samples.

## Commit

feat(analyzer): make estimated hold a note-only row

Guessed market hold should not score like a real measurement or decide a price tag. Turning it into a zero-impact informational row keeps the score honest and lets receipts show both the missing market read and the hold guess.
