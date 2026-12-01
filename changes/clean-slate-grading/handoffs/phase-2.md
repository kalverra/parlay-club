# Phase 2: Phase 2: Switch the slip panel and pick tray

## Done

### Task 4: Render the slip panel from `ReviewSlip`: two pills with `<details>` receipts on each leg, the Parlay grade card with its rows and `#construction-review` link, the pacing line and note, and the Construction review banners with leg chips; add the `--chance-1`…`--chance-4` tokens for both themes; remove the old slip grade, role chip, Reach chip, On pace chip, signal pills, and warning cards from the slip templates; handler tests assert the new markup and the absence of old classes.

- The slip panel now reads `analyzer.ReviewSlip`: each leg gets tinted hit-chance and Value pills with `<details>` receipts, the Parlay card renders its signed rows and its `#construction-review` link, the pacing line and note sit under it, and Construction review banners carry severity, title, detail, and leg chips that scroll to the leg rows.
- Added `--chance-1` through `--chance-4` neutral tint tokens and `.chance-*` classes to all three themes, plus `.lint-red`, `.lint-yellow`, and `.lint-green` banner classes. A CSS test keeps the chance tokens out of the grade, danger, warning, and positive palettes.
- Removed the old slip grade, role chip, Reach chip, On pace chip, signal pills, and `data-rule` warning cards from the slip panel. Handler tests assert the new data attributes and the absence of the old ones.
- Moved the receipt sentences for chance source and payout share onto `HitChance` methods so the view only maps fields to template slots and classes.

### Task 5: Render the pick tray from the same review against the whole shared slip, keeping the own-leg banner filter, with handler tests for `tray-updated` and `slip-updated` refreshes.

- The pick tray now builds one `analyzer.ReviewSlip` over every member's legs, attaches each report to the viewer's tray legs, and renders the same `leg-review-pills` and `slip-review` partials as the slip panel.
- Construction banners are filtered to findings naming at least one of the viewer's legs through `reviewForOwner`; the Parlay grade and pacing still describe the whole ticket.
- Tray leg rows carry `id="slip-leg-<id>"`, drop the implied-chance chip and old build-grade card, and render the chance and Value pills with their receipts.
- Added handler tests for a `tray-updated` board add and a `slip-updated` research add, each asserting the tray recomputes the review after the change.
- Removed `analyzerView`, `onPaceChip`, and the now-unused `AnalyzerView` type because the tray was their last caller.

### Task 6: Docs: rewrite `docs/concepts/analyzer.md` and `docs/concepts/slips.md` for the slip and tray surfaces, and update the `AGENTS.md` product-rule example to a linter heads-up instead of wind.

- Rewrote `docs/concepts/analyzer.md` around the review: hit chance and its four neutral tints, the Value grade table and
  letters, the Parlay grade rows, sweat pacing, and the construction linter with its 14 rules and fail-soft behavior.
- Documented what the slip panel and pick tray render: two `<details>` pills per leg, the Parlay card with its
  `#construction-review` link, pacing, and the banners, including the tray's own-leg filter and its refresh events.
- Rewrote the slip panel's leg row, the hub's review summary, the tray, the live view, and the grading section in
  `docs/concepts/slips.md`; removed the On pace chip paragraph and the role-chip/signal-pill/drawer copy.
- Changed the `AGENTS.md` tone example to a linter heads-up ("Heads up: favorite and the under. Those two want different
  games").
- Regenerated `docs/llms.txt` from the new front matter; only the Analyzer and Slips summaries changed.

## Deviations

### Task 4

- The task said "both themes," but the repo has three (`paper-turf`, `redzone`, `almanac`), so all three received the chance tokens.
- Live slips now also show the review section and leg pills, not only the open pre-lock panel.
- Removed the old median-trap panel tests with the warning cards they covered. The research line-context phase is the new home for those facts.

### Task 5

- Several old analyzer tests used `pick-tray` as a rendering vehicle for `build-grade-l1`. They now render the slip panel's highlights strip, the remaining surface that still uses the old grade card, so the coverage survives until that phase deletes it.
- The help-bubble test no longer treats the tray as a bubble screen or requires a `slip-grade` or `rule-` fragment; the new pills and banners carry no help links.

### Task 6

- The docs still describe the old `EngineV2` Build Grade on the board, the highlights strip, the research bet page, and
  the Record Book, because those surfaces have not switched yet. `analyzer.md` keeps a compact Build Grades section so
  the existing `#build-grades-and-3-layer-progressive-disclosure` links in the rules reference and Docs hub still
  resolve.
- `slips.md` was already over its 640-line budget. The new copy was tightened to stay within it.
- The `docs index` regeneration also rewrote the unrelated Deploy summary in `docs/llms.txt`; that line was restored so
  the change stays scoped to the two docs.

## Open issues

### Task 4

- `SlipView.Analyzer` and `LegView.Grade` are gone. The tray, board, highlights strip, and research surfaces still use `AnalyzerView` and `GradeView` through their own fields, so those phases must switch to `ReviewSlip`.
- `SlipReviewView.Legs` is used only to attach each leg's report; the template never ranges over the map.
- The pacing note renders only when the analyzer returns one. A one-window slate has a line and no note.
- Payout share reads 100% on a one-leg slip, because that leg is the whole ticket.

### Task 5

- A construction chip for a friend's leg points at `#slip-leg-<id>`, which exists in the tray only for the viewer's own legs, so that chip will not scroll from the tray. The finding still renders, and the viewer's own chips scroll.
- The tray no longer reads `GradingEngine`. Board and research still use the old engine views until their surface phases.

### Task 6

- `docs/reference/analyzer-rules.md` still documents the old warnings and `EngineV2`; `analyzer.md` links to it only as
  that older engine's reference. The docs-hub phase should fold in `analyzer.Catalog()` and retire the stale parts.
- `/docs/grading` still renders `RuleDocs()`, so the new value and lint codes are not in the in-app guide yet.
- The slip panel still prints the human `Vegas Implied` percentage beside the new chance pill. The docs describe both
  until a later surface pass removes one.

## Next-phase notes

### Task 4

- `leg-review-pills` and `slip-review` are standalone partials and can be reused by the tray and board phases.
- The tray can mirror `slipPageData`: build analyzer legs, call `FillPositions`, then `ReviewSlip`, and attach `review.Legs[leg.ID]` to each tray leg.
- `HitChance.Band` maps to `chance-1` through `chance-4`; `LintSeverity` maps Red, Yellow, and Green to `lint-red`, `lint-yellow`, and `lint-green`.
- `Explanation.Anchor` is exposed as `AnchorHref` with a leading `#`, so any future anchored row can link without template string work.

### Task 5

- Reuse `leg-review-pills` and `slip-review` on the board and research bet page; `reviewForOwner` is the pattern for a surface that shows only one person's findings.
- Tray leg reviews come from `review.Legs[leg.ID]`; build the analyzer legs with `analyzerLegsForSlip`, call `FillPositions`, then `ReviewSlip` once per request.

### Task 6

- When the board and research switch, delete the Build Grades section from `analyzer.md#surfaces-on-the-older-engine`
  and point those surfaces at `ReviewSlip`; the highlights paragraph in `slips.md` moves at the same time.
- When the docs hub renders `Catalog()`, the value, parlay, and lint tables in `analyzer.md` can shrink to links, which
  should free enough lines to describe the new surfaces in more detail.
- `slips.md` has no line headroom left; budget any addition against a removal in the same edit.

## Files touched

- `AGENTS.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/llms.txt`
- `internal/analyzer/value.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/review.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: test 500ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
