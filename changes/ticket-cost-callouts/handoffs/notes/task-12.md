## Done

- Replaced the market report's A–F parlay summary with `CutBandSummary` / `CutBandRow` (`cut_bands` JSON, `avg_cut_pct`) computed by `analyzer.CutBandLabels` and `analyzer.CutBandIndex` over the same seeded sampler, and bumped `eval.SnapshotVersion` from `v4` to `v5`.
- Changed `cmd/eval` text output, the `/docs/market-eval` view and template, and the eval/web tests to the four book-cut bands; removed the now-unused `gradeClass` helper.
- Added `TestNoLegacyParlayLettersOnRenderedPages`, which renders the slip, tray, Build, research, Record Book, recap, grading guide, and market report and rejects `Parlay A`–`Parlay F`, `Grade A`–`Grade F`, `Parlay grade`, and "Let it ride".
- Replayed a migrated copy of the 2026-12-29 clone: 31 checked slips of 37 graded slips, 2 callouts (2 of 31, both `callout_rip_off`), and cut bands of 2 / 19 / 6 / 4 for under $10, $10–19, $20–29, and $30 and up. The eval sampler reaches 8,750 synthetic slips on the same clone.
- Fixed an existing `unparam` lint failure in `addScreenshotSlip` so the lint gate passes.

## Deviations

- The replayed cut bands are 2, 19, 6, and 4 rather than the design's 2, 19, 7, and 3. Slip 12 sits at a 29.76% cut, which rounds to about $30 and lands in `$30 and up` under the shared `analyzer.CutBandIndex` rounding that matches the Record Book; using raw unrounded thresholds would give 7 and 3.
- The eval JSON field and type names changed from `parlay_grades` / `ParlayGradeSummary` to `cut_bands` / `CutBandSummary`, and the average field became `avg_cut_pct`; no living docs pinned the old JSON names.

## Open issues

- `eval.SnapshotVersion` is now `v5`, so the published report key is `eval/market-eval-v5/`; the normal deploy/report workflow must regenerate and publish the v5 snapshot before serving a fresh market report.

## Next-phase notes

- None. This is the last task of the change.

## Commit

feat(eval): report book cut bands

The market report still grouped synthetic slips by the deleted Parlay letter, so it no longer matched the cut users see. It now reports the same seeded slips across the four book-cut bands and bumps the snapshot version to refresh cached reports.
