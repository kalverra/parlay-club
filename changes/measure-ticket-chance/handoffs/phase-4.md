# Phase 4: Phase 4: Show it on the eval page

## Done

### Task 8: Add the ticket section with the neutral bar option, table, bucket disclosure, "Too few…

- Added the **Do whole tickets land as often as we say?** section after leg calibration on `/docs/market-eval`, with the intro copy, real-week note copy, and a six-bar same-game excess chart.
- Added a `Neutral` option to `buildDivergingBarChart`; the ticket chart now uses `fill-line-strong` instead of positive/danger colors because a positive excess is not good news.
- Added the five-column ticket table (`Ticket`, `We said`, `Same game`, `Different games`, `Same-game extra`), excess intervals on enough rows, and a predicted-chance bucket `<details>` disclosure; rows and buckets without `Enough` show `Too few to say`.
- Added handler tests for a full report, a sparse report with the real week count in the note, and the neutral chart; updated the theme SVG count from three to four.
- Checked the section at 375px in dark (RedZone) and light (Almanac) using Chrome device emulation: no page-level horizontal overflow, and both tables fit inside the card. Updated the Market-Wide Eval entry in `docs/concepts/docs-hub.md`.

### Phase review fix

- Combined `ticketExpectedText` and `ticketExpectedHint` into one `ticketExpected` function with a named `ticketExpectedSameThreshold` constant.
- Removed the unused `MarketEvalTicketBucketView.Games` field and its assignment.
- Added a `tooFewToSay` package constant and used it in all three places.
- Corrected the sparse-row test comment to say the chart has two bars.

## Deviations

### Task 8

- When same-game and cross-game predicted chances differ by at least 0.05 points, the `We said` cell shows both values (`same / different games`) with a small hint rather than silently using one baseline.
- The bucket disclosure combines lean/scope in one cell and predicted/actual in another so the bucket table fits 375px without horizontal overflow; the main table keeps the exact requested five columns.

## Open issues

None.

## Next-phase notes

### Task 8

- Phase 4 is complete; closeout can record the new section and its 375px check.

## Files touched

- `docs/concepts/docs-hub.md`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `web/static/app.css`
- `web/templates/market_eval.html`

## Run log

- Mode: 
- Checkpoints: task-8, phase-4-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 9.3s, test 6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
