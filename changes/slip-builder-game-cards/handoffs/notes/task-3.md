### Done

- Updated the slate card paragraph in `docs/concepts/slips.md` to describe the card's four rows: matchup and kickoff, venue and weather, lines-only spread/total with the lines-only DK/FD badge, prop count as text, and the sibling signal footer linking to the Signals screen.
- Updated the split-line badge paragraph in `docs/concepts/slips.md` so slate cards keep logos and lines without prices or chances, while the tray, legs, Grade-view picks, and highlights keep the price-chance pair.
- Updated the slate card paragraph in `docs/reference/routes.md` to match: no moneyline, parenthesized price, price-chance pair, Price tag count, or top-props line, plus the per-game `+EV` and `Promising Picks` footer links.

### Deviations

None.

### Open issues

None.

### Next-phase notes

- Phase 1 is complete; Phase 2 trims the price-tag explainer's game-card badge references in `changes/price-tag-badge-explainer/design.md`.
- `good-vibes docs lint` reports 0 errors (warnings are pre-existing and unrelated to these edits).

### Commit

docs(slips): describe lines and signal links on slate cards

Slate cards now lead with lines and per-game signal counts instead of price calls, so the docs describing the card and its split-line badge need to match the new behavior.
