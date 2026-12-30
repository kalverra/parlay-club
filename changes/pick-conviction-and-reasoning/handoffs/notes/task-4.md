## Done

- Added `internal/record/conviction.go` with the shared `ratedLegs` filter, `BuildConvictionCalibration`, and `BuildConvictionRows` for Co-Op and Versus legs.
- Shared the Market-Wide Eval plot frame through a new `calibration-axes` partial in `web/templates/partials.html` and used it from `market_eval.html` and the new member calibration card.
- Rendered the Pick conviction section (calibration plot, summary and comparison line, confidence-tier and reason-tag rows, plus the below-threshold `N of 10 rated picks so far` card) on `/record/members/{id}` for Co-Op and Versus.
- Added builder tests for threshold, band averages, thin-band fading, bounds, all three comparison endings, copying Vegas, Versus input, filtering, and rows; added web handler tests for both modes, period filtering, and empty states.
- Updated `docs/concepts/record-book.md` and added **Pick conviction** to `GLOSSARY.md`.

## Deviations

- `MemberBet` and `VersusMemberMatch` do not carry a kickoff timestamp, so `ratedLegs` orders picks by week, slip creation time, slip ID, then leg ID, matching the existing Record Book chart builders instead of week, kickoff, leg ID.
- `BuildConvictionRows` accepts the same `ConvictionInput` as the chart builders but filters decided legs separately from `ratedLegs`, so `Pure vibes` and reason-tag rows can include legs without an estimate while charts still require both `est_hit_pct` and `vegas_hit_pct`.
- Bumped `docs/concepts/record-book.md`'s `max_lines` budget to 380 because the doc was already over its old 310-line cap and now documents Pick conviction.

## Open issues

None.

## Next-phase notes

- Reuse `ratedLegs` and `convictionLegsFromInput` in `internal/record/conviction.go` for `BuildConfidenceByWeek`, `BuildAccuracyTrend`, and `BuildGroupConvictionScatter`.
- `ConvictionInput` currently switches on `Mode` between `CoOpBets` and `VersusMatches`; the member page builders in `internal/web/record.go` populate it for Co-Op and Versus.
- The shared `calibration-axes` partial is defined in `web/templates/partials.html` with the fixed `0 0 320 200` frame used by both Market-Wide Eval and Pick conviction calibration.

## Commit

feat(record): add pick conviction calibration

Members can now see whether their saved chances beat or trailed Vegas's on the same settled picks. The calibration card and tier/reason rows turn stored conviction into readable feedback while keeping thin samples faded.
