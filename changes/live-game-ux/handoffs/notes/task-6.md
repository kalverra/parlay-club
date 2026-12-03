## Done

- Updated `docs/concepts/slips.md` (`## Live progress`) to document early-bust Live View persistence for `GRADED` slips with active games, `Before`/`Now` probability display (omitting `X% implied`, `implied-prob`, and pre-game Hit chance pills on live/settled cards), and the condensed `GRADED` top section when `LiveMode` is false.
- Documented segmented parlay and prop progress bars (unit chunks for counting-stat props, `OVER` vs. `UNDER` fill semantics, and continuous bars for spread/ML/anytime TD), 4-quarter (`Q1`–`Q4` + `OT`) game progress bars with localized kickoff timestamps, and notable-play marker dots with the `"All N plays"` feed.
- Verified `good-vibes docs lint` passes with 0 errors and 0 warnings on `docs/concepts/slips.md` and ran `good-vibes docs index`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document live game UX updates in slips concept doc

Update the slips living doc so it matches the early-bust Live View persistence, Before/Now probability display, segmented parlay and prop bars, quartered game bars, and notable play indicators.
