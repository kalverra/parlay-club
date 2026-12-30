## Done

- Combined `ticketExpectedText` and `ticketExpectedHint` into one `ticketExpected` function with a named `ticketExpectedSameThreshold` constant.
- Removed the unused `MarketEvalTicketBucketView.Games` field and its assignment.
- Added a `tooFewToSay` package constant and used it in all three places.
- Corrected the sparse-row test comment to say the chart has two bars.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

refactor(web): remove ticket calibration view duplication

The ticket calibration view repeated the "Too few to say" copy, the expected-value branching, and an unread bucket game count. Consolidating them keeps the display rules in one place.
