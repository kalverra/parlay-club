# Phase 1 fix note

## Done

- Rewrote the pick-slate card bullet in `docs/concepts/phone-ui.md` to match the lines-only card and sibling signal footer.
- Scoped the no-moneyline assertion in `TestPickBoardLinksGameCardsWithHTMXAndHrefFallback` to the card anchor so the open detail's Moneyline label cannot break it.
- Removed the unused `$parts` assignment from `card-split-line-badge` in `web/templates/media.html`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(pick): drop stale slate card doc and scope test

The phone UI doc still described the old price strip and the board test scanned the whole page for a label the detail legitimately prints.
