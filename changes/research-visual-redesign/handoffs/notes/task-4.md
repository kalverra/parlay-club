## Done

- Merged the bet selection, Hit chance (`%`), FanDuel vs. DraftKings snapshot, Fair reference, `+ Add` form, and all-books disclosure into one `data-bet-summary` top card in `web/templates/research_bet.html`.
- Attached the `term-tip` explainer (`fair-odds`, label `Fair reference`) to the Fair reference row while preserving `data-provenance="Fair No-Vig Est."` and the `De-vig fair` note.
- Moved `<details data-all-books>` inside the top card and removed the redundant Consensus, Best price, and Your book summary cards, leaving the compact book-price list.
- Updated `internal/web/research_test.go` to assert the unified top card contains selection, pricing, fair reference term-tip, all-books toggle, and add form, and adjusted hierarchy/order checks for the moved all-books disclosure.

## Deviations

- None.

## Open issues

- `BetPricingView` still carries `Consensus*`, `Home*`, and related fields that the templates no longer render now that the redundant summary cards are gone; no Go behavior changed.
- `data-all-books` now appears before `data-line-context` and the player panel instead of below them, so tests that slice the page after `data-all-books` should scope to the details block instead.

## Next-phase notes

- The top card exposes `data-bet-summary`, `data-fair-reference`, and `data-term-tip="fair-odds"`; `data-snapshot-section`, `data-fdk-snapshot`, and `data-snapshot-book` remain in place for existing hooks.
- Phase 3's embedded player and team tasks should keep the unified top card as the single summary surface and avoid reintroducing duplicate summary tiles below it.
- `good-vibes verify generate` ran after the template class changes.

## Commit

feat(research): consolidate bet summary card

Research pages repeated the same selection, pricing, and book context across separate cards, pushing the actual chart below the fold. Merging them into one top card with an inline all-books disclosure keeps the decision info together while dropping duplicate summary tiles.
