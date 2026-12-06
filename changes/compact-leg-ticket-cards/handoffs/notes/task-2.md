# Task 2 Notes

## Done

- Added `ImpliedChance` to `BetPreviewView` in `internal/web/research.go` and populated it in `buildBetPreview` using `parlay.FormatChance(parlay.ImpliedProb(bet.Odds))`.
- Updated the `research-bet-preview` partial in `web/templates/partials.html` to render `{{.ImpliedChance}} implied` (`data-preview-implied`) alongside `Fair` edge in the book snapshot, best-price fallback, and standalone implied-chance row.
- Added assertions in `TestResearchBetPreviewPlayerProp` and `TestResearchBetPreviewGameLine` in `internal/web/research_test.go` verifying `data-preview-implied` and the rendered implied chance text.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `research-bet-preview` now displays each leg's implied chance (`data-preview-implied`), so Phase 2–4 surface migrations can safely remove per-leg `implied` text from compact primary rows.

## Commit

feat(research): show per-leg implied chance in bet preview

Move per-leg implied probability into the lazy Research preview drawer so compact ticket-card rows can drop redundant implied text without losing odds-to-probability context.
