# Phase 3: Phase 3: Record Book charts

## Done

### Task 4: Add `ratedLegs` and `BuildConvictionCalibration` in `internal/record/conviction.go`…

- Added `internal/record/conviction.go` with the shared `ratedLegs` filter, `BuildConvictionCalibration`, and `BuildConvictionRows` for Co-Op and Versus legs.
- Shared the Market-Wide Eval plot frame through a new `calibration-axes` partial in `web/templates/partials.html` and used it from `market_eval.html` and the new member calibration card.
- Rendered the Pick conviction section (calibration plot, summary and comparison line, confidence-tier and reason-tag rows, plus the below-threshold `N of 10 rated picks so far` card) on `/record/members/{id}` for Co-Op and Versus.
- Added builder tests for threshold, band averages, thin-band fading, bounds, all three comparison endings, copying Vegas, Versus input, filtering, and rows; added web handler tests for both modes, period filtering, and empty states.
- Updated `docs/concepts/record-book.md` and added **Pick conviction** to `GLOSSARY.md`.

### Task 5: Add `BuildConfidenceByWeek` and `BuildAccuracyTrend`, and render both under the plot…

- Added `BuildConfidenceByWeek` in `internal/record/conviction.go` with a bar per week with a rated pick, fixed ±60 axis, zero line, Vegas tick, clamped geometry with true gaps in popovers, faded weeks under 5 picks, 2-week threshold, and sideways scrolling past 12 bars.
- Added `BuildAccuracyTrend` with a rolling 20-pick window plotting Vegas's average Brier score minus the player's, the 20-pick threshold card, latest-window captions, popovers translating into both averages, and bounded coordinates.
- Wired both builders into `RecordConvictionView` and rendered them as `conviction-confidence-week` and `conviction-accuracy` cards in `web/templates/record_parts.html` under the calibration plot.
- Added builder tests for thresholds, fading, clamping, scrolling, rolling windows, tie/ahead/behind captions, filtering, and bounds; added handler tests for Co-Op, Versus, thin weeks, and accuracy thresholds.
- Updated `docs/concepts/record-book.md` with both charts and chart table rows.

### Task 6: Add `BuildGroupConvictionScatter` and render it beside **Skill vs. Chalk** on…

- Added `BuildGroupConvictionScatter` in `internal/record/conviction.go` with 5-rated-leg per-member and 2-member thresholds, shared rated-leg filtering, solid player-average dots, hollow Vegas dots on the same picks, faint connecting lines, initials, bounded geometry, popovers, and member drill-down links.
- Wired the group scatter into `buildRecordPage` and `web/templates/record_group.html`, rendering **Conviction vs. Vegas** beside **Skill vs. Chalk** in a phone-first responsive grid on the Co-Op `/record` page.
- Added builder tests for thresholds, filtering, averages, dot geometry, copy-Vegas overlap, all-time links, and viewBox bounds, plus handler tests for Co-Op rendering, period scoping, one-member hiding, and Versus omission.
- Updated `docs/concepts/record-book.md` with the group chart and chart table row, and `docs/concepts/slips.md` with the pick reasoning sheet, locking/preservation, warning, slip/tray display, and privacy rules.

## Deviations

### Task 4

- `MemberBet` and `VersusMemberMatch` do not carry a kickoff timestamp, so `ratedLegs` orders picks by week, slip creation time, slip ID, then leg ID, matching the existing Record Book chart builders instead of week, kickoff, leg ID.
- `BuildConvictionRows` accepts the same `ConvictionInput` as the chart builders but filters decided legs separately from `ratedLegs`, so `Pure vibes` and reason-tag rows can include legs without an estimate while charts still require both `est_hit_pct` and `vegas_hit_pct`.
- Bumped `docs/concepts/record-book.md`'s `max_lines` budget to 380 because the doc was already over its old 310-line cap and now documents Pick conviction.

## Open issues

None.

## Next-phase notes

### Task 4

- Reuse `ratedLegs` and `convictionLegsFromInput` in `internal/record/conviction.go` for `BuildConfidenceByWeek`, `BuildAccuracyTrend`, and `BuildGroupConvictionScatter`.
- `ConvictionInput` currently switches on `Mode` between `CoOpBets` and `VersusMatches`; the member page builders in `internal/web/record.go` populate it for Co-Op and Versus.
- The shared `calibration-axes` partial is defined in `web/templates/partials.html` with the fixed `0 0 320 200` frame used by both Market-Wide Eval and Pick conviction calibration.

### Task 5

- `BuildGroupConvictionScatter` can reuse `convictionLegsFromInput` and `ratedLegs` in `internal/record/conviction.go`; the group comparison still needs implementing and rendering beside **Skill vs. Chalk** on `/record`.
- Exported constants for thresholds are `MinConfidenceByWeekWeeks`, `MinConfidenceWeekPicks`, `ConfidenceGapAxisMax`, `MinConvictionAccuracyPicks`, and `ConvictionAccuracyWindow`.
- The conviction section renders the weekly chart before the accuracy card and tier/reason tables; the accuracy threshold card uses `data-conviction-accuracy-threshold`.

### Task 6

- `BuildGroupConvictionScatter` takes a `GroupConvictionInput` of `GroupConvictionMember{UserID, Name, Bets}` populated from `report.Book.Leaderboard` and `report.MemberBets`; it is Co-Op only and hidden on Versus and Pick-Em.
- Threshold constants are `MinGroupConvictionPicks` (5) and `MinGroupConvictionMembers` (2).
- The group card uses `data-record-chart="conviction-scatter"` and shares the `sm:grid-cols-2` grid with `skill-chalk` only when both charts show.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/llms.txt`
- `internal/record/conviction.go`
- `internal/record/conviction_test.go`
- `internal/web/record.go`
- `internal/web/record_conviction.go`
- `internal/web/record_conviction_test.go`
- `web/static/app.css`
- `web/templates/market_eval.html`
- `web/templates/partials.html`
- `web/templates/record_group.html`
- `web/templates/record_member.html`
- `web/templates/record_parts.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/record-book.md, docs/concepts/slips.md, docs/llms.txt, generate 400ms, mod 0s, lint 9.9s, test 7.5s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
