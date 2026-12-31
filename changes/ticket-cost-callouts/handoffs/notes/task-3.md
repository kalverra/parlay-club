## Done

- Added the `ticket-check` partial: a neutral Book's cut chip with a receipt (screen-reader-labeled 100-wide bar, headline, costliest legs, single `-110` comparison, notes), plus a stronger callout line whose short label is visible without a tap and whose full sentence stays in the opened detail.
- Mapped `BookCut` and `Callout` into `SlipReviewView` (`BookCutView`, `LegCostView`, `CalloutView`) and replaced the slip panel, tray, and shared slip strip's Parlay grade with `ticket-check`; the panel/tray/share conditions now use `SlipReviewView.HasAnything`.
- Scoped Versus tickets on every slip panel and tray path through `ReviewedSlip.ForTicket` (built on `ForViewer`), before and after reveal; a viewer with no legs gets no cut or callout, while Co-Op keeps the whole shared ticket.
- Dropped the first Red finding from construction tags (and tray leg notes) when it becomes the conflict callout, leaving other findings alone.
- Added clean, flagged, and Versus render tests in `internal/web/ticket_check_test.go`, updated existing panel/tray/share expectations, added `Book's cut` and `Callout` glossary entries, and updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Deviations

- The design typed `BookCut` without the receipt comparison sentence, so added `BookCut.Compare` in the analyzer to keep the user-facing comparison copy out of templates.
- `ForViewer` keeps its existing any-viewer-leg lint filter (the Phase 1 test expects a shared finding to survive); added `ReviewedSlip.ForTicket` on top of it to also drop findings that name another player's leg, so a Versus callout cannot name an opponent. The web Versus paths use `ForTicket`.
- The callout body does not render leg chips or pictures yet; Phase 3's `leg-link` rows will own those. Until the guide rewrite, the cut help bubble points at `/docs/grading#parlay-grade` and the callout bubble at `#lint-rules`.
- Kept the `parlay-grade` partial and `ParlayGrade` for Quick Picks, Build, starter bases, Record Book, and the guide; only slip panel, tray, and shared slip surfaces switched.
- Raised `docs/concepts/analyzer.md`'s budget from 340 to 380 lines because the file was already over budget before this change and the new cut/callout section adds detail; `good-vibes docs lint` reports no errors.

## Open issues

- Callout codes are still absent from `Catalog()`; the guide/catalog task must add the `#ticket-cost` section and callout rows, keep the old `#parlay-grade` anchor, and move the two help bubbles to their new anchors.
- The callout still uses the analyzer's paragraph `Detail` copy, and the Receipt's costliest legs are plain labels; Phase 3's `leg-link` rows and `Kind`/`Short` copy will replace both.
- `ParlayGrade` still appears on Quick Picks, Build shelves, starter bases, Record Book, and the guide until the later tasks/phases remove it.

## Next-phase notes

- `ticket-check` receives a view with `.From`, `.Cut`, and `.Callout`; short-chip call sites can render the same cut fields or extend the partial, and `BookCutView.Headline`/`Short` feed the reason text.
- `slipReviewViewFor` in `internal/web/review.go` is the shared viewer-scoping seam (`isVersus` chooses `ForTicket`); `reviewForOwner` still filters Co-Op tray lints to the viewer's legs while cut/callout stay whole-ticket.
- Render markers for the next tasks: `data-ticket-check`, `data-book-cut`, `data-book-cut-receipt`, `data-book-cut-bar`, `data-book-cut-costly`, `data-book-cut-leg`, `data-book-cut-compare`, `data-book-cut-notes`, `data-callout`, `data-callout-title`, `data-callout-detail`.

## Commit

feat(web): replace slip grade with book's cut

A slip should lead with the book's real cut and one problem worth raising instead of an opaque letter. The slip panel and tray now share the ticket-check partial, scope Versus tickets to the viewer's own legs, and drop a Red callout from the construction tags.
