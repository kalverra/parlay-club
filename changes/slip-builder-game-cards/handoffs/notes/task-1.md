## Done

- Slate cards now show the spread and total as lines only, with the prop count as text, kickoff beside the matchup, and no moneyline, price parentheses, price-chance markup, grade-count pills, or top-props row.
- Added a card-only `card-split-line-badge` partial in `web/templates/media.html` and `cardSplitLineBadge` so DK/FD split lines keep their logos and lines without prices or chances; the shared badge still carries prices and chances elsewhere.
- Deleted the card's price and insight fields plus the now-unused helpers (`GameGradeBadge`, `Moneyline`, `GradeBadges`, `TopPlayersSummary`, `gameCardInsights`, `gameCardInsightsByGame`, `abbreviatePlayerName`, `moneylineSummary`, `withNonStandardPrice`, and `SplitLineParts.PlainChance`).
- Updated the pick board tests to assert the lines render and that no moneyline, parenthesized price, price-chance markup, or removed data hook remains on a card.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 2 adds the signal footer as a sibling of the card anchor; the card anchor currently has three text rows (matchup/kickoff, venue/weather, lines/props) in `pick-slate`.
- `cardAnchorContaining` in `internal/web/pick_test.go` isolates a game card anchor from the shelf; task 2 can reuse it for signal-chip assertions and the nested-anchor guard.

## Commit

feat(pick): strip price calls from slate cards

The slate card should lead with lines and signals, not prices, so the card now renders only spread and total numbers plus the prop count while the price-tag and top-props rows retire.
