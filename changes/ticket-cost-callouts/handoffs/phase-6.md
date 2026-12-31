# Phase 6: Phase 6: Remove the letter and measure

## Done

### Task 11: Replace `ParlayGrade` with `BuildScore`, switch every `Letter == ""` check to…

- Replaced analyzer `ParlayGrade` with the hidden `BuildScore` (`Scored`, `Score`, `Bloat`) on `SlipReview.Build`; deleted the letter bands, verdict tables, old row builders, and `ParlayLetter` while keeping `ScoreParlay` and `TicketHoldPct` results unchanged.
- Switched highlights, optimizer, starter bases, and replay from `Letter`/`Grade` to `Build.Scored`/`Build.Score`/`Build.Bloat`; kept the chance breakdown's vig-stack flag from `Cut.Share`.
- Removed the legacy `RecordGrades.Slips` map and `SlipEntry.ParlayGrade` field, plus the old tests that read replay letters.
- Deleted the unused `ParlayGradeView`, `parlay-grade` partial, `slip-review-row` partial, and its template registration; updated the in-app docs hub copy.
- Removed `Parlay grade` from `GLOSSARY.md`; updated the odds diagram and analyzer prose in `ARCHITECTURE.md` and the remaining living docs for the cut, callout, and hidden build score. Docs lint passes and the captured suggestion snapshot still matches.

### Task 12: Change the market report, its JSON, web page, and `cmd/eval` output to the cut bands…

- Replaced the market report's A–F parlay summary with `CutBandSummary` / `CutBandRow` (`cut_bands` JSON, `avg_cut_pct`) computed by `analyzer.CutBandLabels` and `analyzer.CutBandIndex` over the same seeded sampler, and bumped `eval.SnapshotVersion` from `v4` to `v5`.
- Changed `cmd/eval` text output, the `/docs/market-eval` view and template, and the eval/web tests to the four book-cut bands; removed the now-unused `gradeClass` helper.
- Added `TestNoLegacyParlayLettersOnRenderedPages`, which renders the slip, tray, Build, research, Record Book, recap, grading guide, and market report and rejects `Parlay A`–`Parlay F`, `Grade A`–`Grade F`, `Parlay grade`, and "Let it ride".
- Replayed a migrated copy of the 2026-12-29 clone: 31 checked slips of 37 graded slips, 2 callouts (2 of 31, both `callout_rip_off`), and cut bands of 2 / 19 / 6 / 4 for under $10, $10–19, $20–29, and $30 and up. The eval sampler reaches 8,750 synthetic slips on the same clone.
- Fixed an existing `unparam` lint failure in `addScreenshotSlip` so the lint gate passes.

### Phase review fix

- Gated `BuildChanceBreakdown`'s `vigStackImpact` call on `review.Build.Scored` so ungraded slips cannot set `HasVigDrag` or print the vig note from their cut alone, and added tests for an ungraded high-cut slip and a `ForViewer` high-cut subset.
- Deleted the dead `Explanation.Anchor` field, `ExplanationView.AnchorHref`, and the `explanationView` anchor branch.
- Commented `sampleParlayBand`'s graded-count gate to explain that it keeps the sampled slip set identical to the old A–F report.

## Deviations

### Task 11

- The market report still needs its A-F bands until Task 12, so the old band thresholds moved from the analyzer into `internal/eval/parlays.go` as `legacyParlayLetter` instead of disappearing immediately.
- Living docs for the market report and offline eval now describe the four cut bands ahead of the Task 12 code change, so no living doc still names the Parlay grade.

### Task 12

- The replayed cut bands are 2, 19, 6, and 4 rather than the design's 2, 19, 7, and 3. Slip 12 sits at a 29.76% cut, which rounds to about $30 and lands in `$30 and up` under the shared `analyzer.CutBandIndex` rounding that matches the Record Book; using raw unrounded thresholds would give 7 and 3.
- The eval JSON field and type names changed from `parlay_grades` / `ParlayGradeSummary` to `cut_bands` / `CutBandSummary`, and the average field became `avg_cut_pct`; no living docs pinned the old JSON names.

## Open issues

### Task 11

- The market report page, JSON, `cmd/eval` output, and Web view still print A-F grade rows until Task 12 replaces them with cut bands and bumps `eval.SnapshotVersion`.
- The no-letters render test and replayed clone numbers belong to Task 12; the market report still shows `Parlay grade (A–F)` until then.
- `BuildScore` no longer tracks an ungraded-leg count; no current surface read it.

### Task 12

- `eval.SnapshotVersion` is now `v5`, so the published report key is `eval/market-eval-v5/`; the normal deploy/report workflow must regenerate and publish the v5 snapshot before serving a fresh market report.

## Next-phase notes

### Task 11

- Use `review.Build` from `ReviewSlip`, and `.Build` on `board.ParlayHighlight` / `board.StarterBase`; the fields are `Scored`, `Score`, and `Bloat`.
- Replace `legacyParlayLetter` in `internal/eval/parlays.go` and the `eval.ParlayGradeSummary` fields with cut-band data; the shared labels live in `analyzer.CutBandLabels` and `analyzer.CutBandIndex`.
- The docs already point the market report and offline eval at cut bands; adjust wording only if Task 12's labels or outputs differ.

### Task 12

- None. This is the last task of the change.

### Phase review fix

Phase 6 is complete. All phase review issues are fixed.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `cmd/server/main_test.go`
- `cmd/server/sandbox_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/phone-ui.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/llms.txt`
- `docs/reference/analyzer-rules.md`
- `docs/reference/routes.md`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/callout.go`
- `internal/analyzer/catalog.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/analyzer/review_test.go`
- `internal/analyzer/value.go`
- `internal/board/highlights.go`
- `internal/board/highlights_test.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_test.go`
- `internal/board/starter_bases.go`
- `internal/board/starter_bases_test.go`
- `internal/eval/cache.go`
- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/parlays.go`
- `internal/eval/report_cache_test.go`
- `internal/eval/tickets_internal_test.go`
- `internal/eval/types.go`
- `internal/record/service.go`
- `internal/refresh/grade_test.go`
- `internal/replay/cache_test.go`
- `internal/replay/record.go`
- `internal/replay/record_test.go`
- `internal/sandbox/history_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/leg_link_test.go`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `internal/web/no_letters_test.go`
- `internal/web/render.go`
- `internal/web/review.go`
- `internal/web/slips_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/templates/market_eval.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-11, task-12, phase-6-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 22.5s, test 10.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
