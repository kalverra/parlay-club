# Task 5 notes

## Done

- Rewrote the leg-fit paragraph in `docs/reference/analyzer-rules.md` so the ticket line has its own explanation:
  where it renders, what `PayoutShare` and `WithoutProb` mean, the example copy, the `about` qualifier, the
  `parlay.FormatChance` formatting, and the cases with no line.
- Expanded the Layer 2 drawer bullet in `docs/concepts/analyzer.md` to name the ticket line's content and its place
  between the fit reasons and the **On its own** line, with the shipped example.
- Reflowed the design's fit-context paragraph to satisfy the markdown formatter (`rumdl` MD013); no wording changed.

## Deviations

- Task 4 had already written a first pass of both sentences while documenting the drawer. This task replaced them with
  copy-level detail instead of adding duplicate paragraphs, so the diff reads as a refinement rather than a new section.
- The design check also flagged the fit-context paragraph's line wrap. The fix is formatting only, outside the two named
  docs, because it was the only remaining rumdl error.

## Open issues

- `good-vibes check` still reports the GLOSSARY `amends` error because the run worktree's proposal is not in `HEAD`; the
  proposal already lists `glossary`, so it should clear once the binary commits the change folder.
- `docs/concepts/analyzer.md` runs 298 lines against its `max_lines: 290` budget, which predates this change.
  `good-vibes docs lint` reports no budget warning for it.
- Both docs quote the -1000 fixture numbers (1.10× lift, 9% share, 5.3% without it, 4.8% on the ticket). If the line's
  copy changes, update both examples with it.

## Next-phase notes

- Phase 4's banned-phrase test should cover `LegFit.TicketLine`; both docs quote the line, so a copy change touches
  them.
- Keep the example aligned with `TestV2_FitTicketContextPricesAHeavyFavorite` so the docs and test assert the same
  numbers.
- Phase 3's on-pace docs should follow the same shape: the concept doc names the chip and drawer placement, and the
  reference doc names the fields and the empty cases.

## Commit

Document the leg-fit ticket line in the drawer

The drawer now shows each leg's ticket line, but the rules reference and the drawer walkthrough never said where it
sits or what the numbers mean. Documenting the copy keeps the fit section readable and gives the tone guard a stated
target.
