## Done

- Added `gameSignalChips` in `internal/web/pick.go`, building plain Signals links per card for non-zero `+EV` and `Promising Picks` counts through `signalsState.WithGame`, and carried them on `PickGameCardView.Signals`.
- Render the signal row in `pick-slate` as a sibling footer beside the card anchor, with `data-game-signals`, `data-game-signal-chip`, accessible labels, and no client script.
- Added `TestPickGameCardsShowSignalCountsAndLinkToTheGameSignals` covering hrefs (`sig`, `gm`, window, risk, boost), counts, the absence of a `good_price` chip, zero-count omission on empty and picked rows, counts matching `/pick/signals/list`, and the no-nested-anchor guard.

## Deviations

- The design's code snippet assigned `card.EVCount` to every non-Stats signal, which would have rendered a `Good Price` chip. The implementation switches on `SignalEV` and `SignalStats` and skips everything else, matching the prose that `Good Price` never appears on a card.
- The design's template snippet used `{{$.Matchup}}` inside `{{range .Signals}}`, which would resolve to the slate rather than the card. The template captures `{{$card := .}}` per card and uses `{{$card.Matchup}}` in the chip label.

## Open issues

None.

## Next-phase notes

- `cardRegionContaining` in `internal/web/pick_test.go` returns a card's markup including the sibling signal footer, for tests that need both the anchor and the chips.
- Task 3 only needs to update the slate card paragraphs in `docs/concepts/slips.md` and `docs/reference/routes.md`; the card now shows matchup/kickoff, venue/weather, lines/props, and a signal footer of `+EV` and `Promising Picks` counts linking to that game's Signals list.

## Commit

feat(pick): add signal links to slate cards

The slate card now surfaces each game's +EV and Promising Picks counts as links straight to that game's Signals list, so people can jump from a matchup to the supporting legs without opening the game first.
