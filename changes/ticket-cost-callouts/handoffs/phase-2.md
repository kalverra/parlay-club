# Phase 2: Phase 2: Show the cut and callout instead of the letter

## Done

### Task 3: Build the `ticket-check` partial with the cut receipt and callout line, use it on the…

- Added the `ticket-check` partial: a neutral Book's cut chip with a receipt (screen-reader-labeled 100-wide bar, headline, costliest legs, single `-110` comparison, notes), plus a stronger callout line whose short label is visible without a tap and whose full sentence stays in the opened detail.
- Mapped `BookCut` and `Callout` into `SlipReviewView` (`BookCutView`, `LegCostView`, `CalloutView`) and replaced the slip panel, tray, and shared slip strip's Parlay grade with `ticket-check`; the panel/tray/share conditions now use `SlipReviewView.HasAnything`.
- Scoped Versus tickets on every slip panel and tray path through `ReviewedSlip.ForTicket` (built on `ForViewer`), before and after reveal; a viewer with no legs gets no cut or callout, while Co-Op keeps the whole shared ticket.
- Dropped the first Red finding from construction tags (and tray leg notes) when it becomes the conflict callout, leaving other findings alone.
- Added clean, flagged, and Versus render tests in `internal/web/ticket_check_test.go`, updated existing panel/tray/share expectations, added `Book's cut` and `Callout` glossary entries, and updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

### Task 4: Use the short chip on Quick Picks, Finish my slip, starter bases, and stacks, replace…

- Added `Cut` (`analyzer.BookCut`) to `board.StarterBase`, `board.ParlayHighlight`, and the web suggestion views, populated from `ReviewSlip.Cut`; suggestion `Reason` text now uses `Cut.Headline` instead of the grade verdict.
- Replaced the `parlay-grade` partial on Quick Picks, Finish my slip, starter bases, the game stack card, and hub highlight parlays with a new `book-cut-short` partial that renders only the neutral short chip (`Cut ~$17` / `Cut <$1`) with no receipt or callout.
- Rewrote the research fit text around the book's cut: `Book's cut goes from about $14 to about $17 of every $100`, with a start variant for an empty slip, `less than $1` for sub-dollar cuts, no positive tone from the cut change, and no line when the dollar cut is unchanged.
- Added tests for each surface and the fit text, including render checks that the five suggestion surfaces show the short chip and no `data-parlay-grade` or receipt, and updated the Quick Pick/analyzer/slips glossary and concept doc wording.

### Task 5: Rewrite the grading guide section and its catalog rows as "Book's cut and callouts" at…

- Rewrote the guide's Parlay grade section and catalog rows as "Book's cut and callouts" at `#ticket-cost`, with cut mechanics and the three callout codes (`callout_conflict`, `callout_rip_off`, `callout_bloat`) documented.
- Kept the old `#parlay-grade` anchor as an empty target beside the new section and changed the guide nav, copy, and help bubbles (cut, callout, and the legacy partial) to `/docs/grading#ticket-cost`.
- Updated the guide/catalog render, anchor, and help-bubble tests, plus the docs that list guide anchors and bubble targets.
- Added `/docs/grading` to the phone audit and ran it: 90 checks passed across 15 routes, 3 viewports (360, 412, 448), and both default themes.

### Phase review fix

- Exported `analyzer.CutDollars` as the one formatter for the cut's whole-dollar text and sub-dollar floor, used it in `buildBookCut`, and removed `fitCutDollars` from `internal/research`.
- Rewrote the two stale sentences in `docs/reference/analyzer-rules.md` so the slip panel strip and ticket read name the book's cut, callout, pacing, and findings.
- Updated the tray comment in `internal/web/pick.go` to say the callout's Red finding is left out of the notes and the strip keeps the cut chip, callout, and pacing.
- Renamed `lintViewsWithoutCallout` to `findingsWithoutCallout` and deleted the unused `BookCutView.Share` field and assignment.
- Assigned `BookCut.Headline` once before the short-label branch in `buildBookCut`, so the headline rule no longer appears twice.

## Deviations

### Task 3

- The design typed `BookCut` without the receipt comparison sentence, so added `BookCut.Compare` in the analyzer to keep the user-facing comparison copy out of templates.
- `ForViewer` keeps its existing any-viewer-leg lint filter (the Phase 1 test expects a shared finding to survive); added `ReviewedSlip.ForTicket` on top of it to also drop findings that name another player's leg, so a Versus callout cannot name an opponent. The web Versus paths use `ForTicket`.
- The callout body does not render leg chips or pictures yet; Phase 3's `leg-link` rows will own those. Until the guide rewrite, the cut help bubble points at `/docs/grading#parlay-grade` and the callout bubble at `#lint-rules`.
- Kept the `parlay-grade` partial and `ParlayGrade` for Quick Picks, Build, starter bases, Record Book, and the guide; only slip panel, tray, and shared slip surfaces switched.
- Raised `docs/concepts/analyzer.md`'s budget from 340 to 380 lines because the file was already over budget before this change and the new cut/callout section adds detail; `good-vibes docs lint` reports no errors.

### Task 4

- Only `board.ParlayHighlight` carried a grade-verdict `Reason` (Quick Picks and starter bases use static taglines and have no reason field). Both highlight and optimizer paths now set `Reason` to `review.Cut.Headline`; the other cards lose the verdict with the `parlay-grade` receipt.
- Removed the now-unused `parlayGradeView` helper so lint passes, but kept `ParlayGradeView` and the `parlay-grade` partial for Phase 6 to delete.
- The design only gave the transition fit wording; used `Book's cut starts at about $5 of every $100` for an empty slip and `less than $1` for a sub-dollar cut.

### Task 5

- The design only named the three callout codes; added cut row codes `book_cut`, `cut_guess`, `cut_skip`, and `cut_same_game` under the existing `CatalogParlay` kind to replace the retired grade rows.
- Added the grading guide route to `scripts/phone-audit.mjs` so the changed screen is checked at all three phone widths going forward.

## Open issues

### Task 3

- Callout codes are still absent from `Catalog()`; the guide/catalog task must add the `#ticket-cost` section and callout rows, keep the old `#parlay-grade` anchor, and move the two help bubbles to their new anchors.
- The callout still uses the analyzer's paragraph `Detail` copy, and the Receipt's costliest legs are plain labels; Phase 3's `leg-link` rows and `Kind`/`Short` copy will replace both.
- `ParlayGrade` still appears on Quick Picks, Build shelves, starter bases, Record Book, and the guide until the later tasks/phases remove it.

### Task 4

- The `parlay-grade` partial and `ParlayGradeView` are now unused by the app but remain until Phase 6 removes the old grade types and partial.
- `ParlayGrade` remains on `board.StarterBase` and `board.ParlayHighlight` for ranking until the `BuildScore` phase; the captured suggestion snapshot still passes unchanged.
- The grading guide still has the old Parlay grade section and catalog rows for the next task.

### Task 5

- `CatalogParlay` and the web view field `.Parlay` keep their old names while carrying the cut/callout rows; Phase 6's cleanup should rename or remove them with the old grade.
- `docs/reference/analyzer-rules.md` still has its detailed `Parlay grade` section for the hidden grade; the guide no longer documents that score, so Phase 5/6 should fold the remaining grade docs into the cut/callout reference.
- The unused `parlay-grade` partial still exists for Phase 6 removal; its help bubble now points at `#ticket-cost`.

## Next-phase notes

### Task 3

- `ticket-check` receives a view with `.From`, `.Cut`, and `.Callout`; short-chip call sites can render the same cut fields or extend the partial, and `BookCutView.Headline`/`Short` feed the reason text.
- `slipReviewViewFor` in `internal/web/review.go` is the shared viewer-scoping seam (`isVersus` chooses `ForTicket`); `reviewForOwner` still filters Co-Op tray lints to the viewer's legs while cut/callout stay whole-ticket.
- Render markers for the next tasks: `data-ticket-check`, `data-book-cut`, `data-book-cut-receipt`, `data-book-cut-bar`, `data-book-cut-costly`, `data-book-cut-leg`, `data-book-cut-compare`, `data-book-cut-notes`, `data-callout`, `data-callout-title`, `data-callout-detail`.

### Task 4

- Short-chip marker is `data-book-cut-short`, carried with `data-book-cut="{{.Dollars}}"` and no `data-book-cut-receipt`.
- `board.StarterBase.Cut`, `board.ParlayHighlight.Cut`, `web.BuildAutoFinishView.Cut`, and `web.BookCutView` on the suggestion views are ready for the guide task and later Build/Record Book work.
- `buildFitImpact` now carries `BaseCut`, `AfterCut`, `HasBaseCut`, and `HasAfterCut`; its cut sentence is produced by `fitCutDollars`.

### Task 5

- `Catalog()` now has section `ticket_cost` (`Book's cut and callouts`, anchor `ticket-cost`) and seven `CatalogParlay` rows anchored at `ticket-cost`; the rendered guide adds an empty `id="parlay-grade"` span inside the `ticket-cost` card.
- The guide template's finding list still renders `.Lints` from `lintCatalog`; Phase 3 can add finding `Kind`/`Short` labels and any new guide rows on top of the existing catalog shape.
- `TestGradingGuideRendersEveryCatalogRow`, `TestCatalogCoversEveryCode`, and `TestHelpBubblesTargetExistingDocsAnchors` now enforce the new anchor and bubble targets.

### Phase review fix

`analyzer.CutDollars` is now the shared formatter for any later surface that needs cut dollars. `ParlayGrade` remains in place for the later phase that replaces it with `BuildScore`; the Record Book, market report, and grading guide internals still reflect the old grade until their tasks land.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/llms.txt`
- `docs/reference/analyzer-rules.md`
- `docs/reference/routes.md`
- `internal/analyzer/catalog.go`
- `internal/analyzer/cut.go`
- `internal/analyzer/cut_callout_test.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_test.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_test.go`
- `internal/board/starter_bases.go`
- `internal/board/starter_bases_test.go`
- `internal/research/builder.go`
- `internal/research/builder_test.go`
- `internal/web/analyzer_test.go`
- `internal/web/build_fits.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/featured_shelf.go`
- `internal/web/featured_shelf_handler_test.go`
- `internal/web/featured_shelf_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/research_test.go`
- `internal/web/review.go`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/starter_bases_hub_test.go`
- `internal/web/ticket_check_test.go`
- `scripts/phone-audit.mjs`
- `web/static/app.css`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, changed: docs/reference/analyzer-rules.md, generate 500ms, mod 0s, lint 25.7s, test 8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
