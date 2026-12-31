# Phase 1: Phase 1: Decide the tag from evidence

## Done

### Task 1: Split the hold row into a scoring measured `hold_drag` and a note-only `hold_drag_est`…

- Split the hold row so measured two-way hold stays `hold_drag` (same points) and the baseline guess becomes `hold_drag_est` with impact 0 and a detail that calls it a guess and says it does not move the tag; `baselineHold` and `LegHold` are unchanged.
- `ValueGrade.Facts()` now returns moving rows sorted by absolute impact first, then informational rows in original order, capped at three, so a leg can show both `hold_drag_est` and `price_thin`.
- Updated analyzer tests for measured vs. estimated rows, zero-impact score invariant, and `Facts()` ordering, both info rows, and the three-row cap.
- Updated existing board, research, and web test expectations that depended on estimated hold moving the score or tag.

### Task 2: Replace the cutpoint function with the evidence decision (`valueGoodMinScore`…

- Replaced the cutpoint tag decision with the evidence rule: `Good Price` needs a positive measured row and a score of 88 or higher; `Rip Off` needs a material measured negative (chalk, poor price, or 3+ hold points over 5%) or two negatives; everything else is `Fair Price`. `Rip Off` is checked first and `hold_drag_est` never scores or decides.
- Reworked verdicts so a nothing-measured `Fair Price` reads "No market read yet. Nothing was measured against this price.", while a measured fair leg reads "Fair price. Nothing measured wrong."; `hold_drag_est` never becomes the deciding row.
- Added the `hold_drag_est` catalog entry with points `0`, clarified `hold_drag` as measured-only, and rewrote the `value_grade` section rule around the evidence rule instead of cutpoints.
- Updated analyzer tests for the tag boundaries, verdict copy, catalog entries, and positive-row/boundary cases; adjusted board, replay, and web fixtures and expectations so the full short suite passes under the new tag mix.

### Task 3: Docs: rewrite the Price tag section of `docs/reference/analyzer-rules.md` and…

- Rewrote the Price tag sections in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`: `hold_drag` is measured-only, `hold_drag_est` is a zero-impact note, tags follow the evidence rule with `Rip Off` first, and `Facts()` ordering, verdicts, and the `baselineHold` distinction for `LegHold` and the vig stack are documented.
- Rewrote the glossary `Price tag` entry and the `Signal` entry's `Good Price` definition in `GLOSSARY.md`.
- Updated the web docs copy in `internal/web/docs.go` (grading hub bullet, FAQ answer, `Good Price` and `Hold drag` glossary entries) and `web/templates/analyzer_guide.html` so user-facing copy no longer states the old cutpoints or a score-only definition.
- `good-vibes docs lint` reports zero errors and `go test -short ./...` passes.

## Deviations

### Task 1

None from the design. Note that Catalog still has only the old `hold_drag` entry; the new `hold_drag_est` catalog row and section rule are left for Task 2 as the design specifies.

### Task 2

None from the design. Existing board, replay, and web fixtures that relied on a 90 score alone being `Good Price` were updated to either supply measured positive rows or expect `Fair Price`; the explorer fixture now reflects its one key-number `Good Price` row and eight `Fair Price` rows.

### Task 3

None from the design. `docs/concepts/analyzer.md` exceeded its 340-line concept budget once changed, so the new Price tag prose was tightened to fit.

## Open issues

### Task 1

- In the web Signals fixtures, the estimated-hold PASS_YDS leg now lands in `Good Price`, so the `Good Price` tab count temporarily rises from 3 to 4 until Task 2's evidence rule moves it to `Fair Price`.
- The board explorer fixture has no market quotes, so every graded row now scores 90 and reads `Good Price`; Task 2 should give it measured quotes or update its pool tests for the evidence rule.
- The slump nudge test's high-hold prop fixture moved to odds -450 so the slip still grades C and still exercises the vig-drag nudge after the leg average rose.
- The research best-fits ordering now places the estimated-hold AnytimeTD card ahead of the unquoted spread card; Task 2's evidence rule will likely change that ordering again.

### Task 2

- The balanced and longshot board highlight pools still select only `Good Price` rows (except Safe, which already widens to `Fair Price`). Phase 2's board-reader task still needs to add Fair fallback there and pin that none emit `Rip Off`.
- The Signals fixture now carries three intended `Good Price` rows (Buffalo ML, Allen PASS_YDS, Shakir REC_YDS over), matching the pre-Task-1 sample after extra books provide positive price rows.

### Task 3

- `docs/reference/analyzer-rules.md` still says highlights keep only `Good Price` legs in "Where the codes show up"; Phase 2 should correct that if the board readers add the `Fair Price` fallback.
- The catalog-driven `/docs/grading` section rule still states the measured score bar (88) from Task 2, matching the engine; the static guide intro and web handbook copy avoid cutpoints and scores.

## Next-phase notes

### Task 1

- Task 2 should add the `hold_drag_est` catalog entry (points `0`) and update the `value_grade` and `hold_drag` catalog rules.
- The evidence rule in Task 2 should reduce the temporary `Good Price` counts in the Signals and board fixtures back to their intended samples.

### Task 2

- Phase 2 should check highlights Quick Picks, Signals, optimizer, and explorer against the new tags and add explicit Fair-fallback tests.
- Phase 2 still needs to bump `eval.SnapshotVersion`, pin the new version, and keep empty `Good Price` policy rows printing.
- The docs pass remains Task 3: analyzer rules, analyzer concept page, glossary `Price tag`/`Signal` entries, and web docs copy.

### Task 3

- Phase 2 still owns board reader Fair fallbacks and tests, the `eval.SnapshotVersion` bump and pin, and eval/replay/web test updates.
- Phase 3 still owns the before/after archive measurement and the phase handoff numbers.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/catalog.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/value.go`
- `internal/analyzer/value_copy_test.go`
- `internal/analyzer/value_test.go`
- `internal/board/explorer_test.go`
- `internal/board/highlights_test.go`
- `internal/board/starter_bases_test.go`
- `internal/replay/record_test.go`
- `internal/research/builder_test.go`
- `internal/web/docs.go`
- `internal/web/pick_test.go`
- `internal/web/signals_test.go`
- `internal/web/slips_test.go`
- `internal/web/starter_bases_pick_test.go`
- `web/templates/analyzer_guide.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: gv-fix changed: GLOSSARY.md, docs/concepts/analyzer.md, docs/reference/analyzer-rules.md, generate 500ms, mod 0s, lint 9.5s, test 9.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
