## Done

- Added the `chance-explain` explain-trigger partial and the six-kind table (`leg`, `leg-implied`, `live`, `combined`, `combined-implied`, `historical`) with glossary entry, context note, and calibration or live-docs link lookup.
- `price-chance` now wraps only the chance span in the trigger when a free call site marks its kind, keeping the outer span, aria label, `ChanceClass`, and price `data-live-key`; free `hit-chance-pill` sites use `hit-chance-pill-explain`.
- Wrapped free Hit chance call sites across the slip, pick, tray, featured shelf, highlights, Record Book, recap, market eval, bankroll, week, research, live, and share templates, while leaving badges inside acting controls untouched and receipts unchanged.
- Added `From` return paths for movement and split-line triggers, including a `PlainChance` opt-out for split-line badges rendered inside game card links.
- Added unit tests for the kind table, trigger markup and fallbacks, wrapped `price-chance`, and the pill explain trigger.

## Deviations

- The shared split-line badge is rendered both in free comparison rows and inside the pick board's game card link. `SplitLineParts.PlainChance` keeps that game-card instance plain while free split-line comparisons open the card.

## Open issues

- The `leg-review-pills` receipts still show only their source label, payout share, and payout multiple; the lead drill link and calibration link inside `data-chance-receipt` belong to the next task.
- Price pairs rendered with `withoutChance` (and the best-fit card's hidden price pair) stay plain because they have no visible chance span to explain.

## Next-phase notes

- For the receipt links, use the existing `LegReviewView.From` as the return path and build the glossary or calibration hrefs from the registry/kind table.
- The page-render guard can now look for `data-chance-explain`; free split-line comparisons carry it, while game-card split lines and the tray summary chance stay plain.
- Live rows with a live pair still show price-only `price-chance`, so their trigger falls back to a plain span; live `data-chance-explain` anchors use `/docs#sys-live` rather than the calibration page.

## Commit

feat(web): explain free chance badges

Free Hit chance badges now open the shared explainer card with wording for their kind and a calibration link, while badges inside controls keep acting as part of the control. One partial and kind table keep the copy and link rules in one place.
