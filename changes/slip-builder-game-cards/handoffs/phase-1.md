# Phase 1: Phase 1: The card leads with lines and signal counts

## Done

### Task 1: Strip the price calls from the slate card: lines-only spread and books-disagree badge…

- Slate cards now show the spread and total as lines only, with the prop count as text, kickoff beside the matchup, and no moneyline, price parentheses, price-chance markup, grade-count pills, or top-props row.
- Added a card-only `card-split-line-badge` partial in `web/templates/media.html` and `cardSplitLineBadge` so DK/FD split lines keep their logos and lines without prices or chances; the shared badge still carries prices and chances elsewhere.
- Deleted the card's price and insight fields plus the now-unused helpers (`GameGradeBadge`, `Moneyline`, `GradeBadges`, `TopPlayersSummary`, `gameCardInsights`, `gameCardInsightsByGame`, `abbreviatePlayerName`, `moneylineSummary`, `withNonStandardPrice`, and `SplitLineParts.PlainChance`).
- Updated the pick board tests to assert the lines render and that no moneyline, parenthesized price, price-chance markup, or removed data hook remains on a card.

### Task 2: Add the signal row: build each card's non-zero `+EV` and `Promising Picks` links…

- Added `gameSignalChips` in `internal/web/pick.go`, building plain Signals links per card for non-zero `+EV` and `Promising Picks` counts through `signalsState.WithGame`, and carried them on `PickGameCardView.Signals`.
- Render the signal row in `pick-slate` as a sibling footer beside the card anchor, with `data-game-signals`, `data-game-signal-chip`, accessible labels, and no client script.
- Added `TestPickGameCardsShowSignalCountsAndLinkToTheGameSignals` covering hrefs (`sig`, `gm`, window, risk, boost), counts, the absence of a `good_price` chip, zero-count omission on empty and picked rows, counts matching `/pick/signals/list`, and the no-nested-anchor guard.

### Task 3: Update the slate card paragraphs in `docs/concepts/slips.md` and…

- Updated the slate card paragraph in `docs/concepts/slips.md` to describe the card's four rows: matchup and kickoff, venue and weather, lines-only spread/total with the lines-only DK/FD badge, prop count as text, and the sibling signal footer linking to the Signals screen.
- Updated the split-line badge paragraph in `docs/concepts/slips.md` so slate cards keep logos and lines without prices or chances, while the tray, legs, Grade-view picks, and highlights keep the price-chance pair.
- Updated the slate card paragraph in `docs/reference/routes.md` to match: no moneyline, parenthesized price, price-chance pair, Price tag count, or top-props line, plus the per-game `+EV` and `Promising Picks` footer links.

### Phase review fix

- Rewrote the pick-slate card bullet in `docs/concepts/phone-ui.md` to match the lines-only card and sibling signal footer.
- Scoped the no-moneyline assertion in `TestPickBoardLinksGameCardsWithHTMXAndHrefFallback` to the card anchor so the open detail's Moneyline label cannot break it.
- Removed the unused `$parts` assignment from `card-split-line-badge` in `web/templates/media.html`.

## Deviations

### Task 2

- The design's code snippet assigned `card.EVCount` to every non-Stats signal, which would have rendered a `Good Price` chip. The implementation switches on `SignalEV` and `SignalStats` and skips everything else, matching the prose that `Good Price` never appears on a card.
- The design's template snippet used `{{$.Matchup}}` inside `{{range .Signals}}`, which would resolve to the slate rather than the card. The template captures `{{$card := .}}` per card and uses `{{$card.Matchup}}` in the chip label.

## Open issues

None.

## Next-phase notes

### Task 1

- Task 2 adds the signal footer as a sibling of the card anchor; the card anchor currently has three text rows (matchup/kickoff, venue/weather, lines/props) in `pick-slate`.
- `cardAnchorContaining` in `internal/web/pick_test.go` isolates a game card anchor from the shelf; task 2 can reuse it for signal-chip assertions and the nested-anchor guard.

### Task 2

- `cardRegionContaining` in `internal/web/pick_test.go` returns a card's markup including the sibling signal footer, for tests that need both the anchor and the chips.
- Task 3 only needs to update the slate card paragraphs in `docs/concepts/slips.md` and `docs/reference/routes.md`; the card now shows matchup/kickoff, venue/weather, lines/props, and a signal footer of `+EV` and `Promising Picks` counts linking to that game's Signals list.

### Task 3

- Phase 1 is complete; Phase 2 trims the price-tag explainer's game-card badge references in `changes/price-tag-badge-explainer/design.md`.
- `good-vibes docs lint` reports 0 errors (warnings are pre-existing and unrelated to these edits).

## Files touched

- `docs/concepts/phone-ui.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `web/templates/media.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 5.1s, test 7.2s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
