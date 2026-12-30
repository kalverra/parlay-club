# Task 8 note

## Done

- Added the **Do whole tickets land as often as we say?** section after leg calibration on `/docs/market-eval`, with the intro copy, real-week note copy, and a six-bar same-game excess chart.
- Added a `Neutral` option to `buildDivergingBarChart`; the ticket chart now uses `fill-line-strong` instead of positive/danger colors because a positive excess is not good news.
- Added the five-column ticket table (`Ticket`, `We said`, `Same game`, `Different games`, `Same-game extra`), excess intervals on enough rows, and a predicted-chance bucket `<details>` disclosure; rows and buckets without `Enough` show `Too few to say`.
- Added handler tests for a full report, a sparse report with the real week count in the note, and the neutral chart; updated the theme SVG count from three to four.
- Checked the section at 375px in dark (RedZone) and light (Almanac) using Chrome device emulation: no page-level horizontal overflow, and both tables fit inside the card. Updated the Market-Wide Eval entry in `docs/concepts/docs-hub.md`.

## Deviations

- When same-game and cross-game predicted chances differ by at least 0.05 points, the `We said` cell shows both values (`same / different games`) with a small hint rather than silently using one baseline.
- The bucket disclosure combines lean/scope in one cell and predicted/actual in another so the bucket table fits 375px without horizontal overflow; the main table keeps the exact requested five columns.

## Open issues

None.

## Next-phase notes

- Phase 4 is complete; closeout can record the new section and its 375px check.

## Commit

feat(web): show ticket calibration on eval page

Practice tickets now appear beside leg calibration so readers can see whether same-game tickets miss by more than the cross-game control. The chart uses a neutral bar tone because a positive excess is not good news.
