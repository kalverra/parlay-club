# Task 5 note

### Done

- `leg-review-pills` receipts now render, inside `data-chance-receipt`, a lead drill link ("What hit chance means") to the matching glossary entry with the kind's context note and calibration link, plus a plain "See how accurate these chances are" link to the calibration page. The source label, summary, payout share, and payout multiple stay intact.
- Added `explainHitChanceReceipt` and `chanceExplainLinkHref` in `internal/web/chance_explain.go` to build both links from the shared kind table and to place `?from=` before any fragment.
- Added template tests for fair and implied receipts, receipts with no return path, and empty chances, plus a unit test for return-path placement on a fragment link.

### Deviations

None.

### Open issues

None.

### Next-phase notes

- Receipt lead links are bare `data-term-drill` anchors like the price tag receipt pattern and deliberately carry no `data-chance-explain`; only free badge triggers carry that marker. The page-render guard can assert receipts keep `data-chance-receipt`, `data-term-drill="hit-chance"`, the matching context, the calibration link, and the three existing receipt fields.
- The receipt lead label is `What hit chance means`, the calibration label reuses `chanceExplainLinkLabel` ("See how accurate these chances are"), and both links forward `LegReviewView.From` as `?from=` when it is a safe path.
- `docs/concepts/analyzer.md` and `docs/reference/routes.md` still need the Task 6 prose update describing what a chance badge does.

### Commit

feat(web): add links to chance receipts

Receipts explained the chance number but offered no path to the term card or the accuracy evidence, so they now lead to both just like free badge cards.
