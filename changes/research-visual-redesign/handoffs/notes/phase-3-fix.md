# Phase 3 fix note

## Done

- Gated `?embedded=1` in the player research handler on `Hx-Request`, so plain visits to a swap link render the self-contained sheet with its header and matchup strip, and added a plain-visit test case.
- Embedded player mode now keeps a compact injury pill, games-played badge, spread/O-U, and game weather line on the game-log chart card so bet pages retain that context.
- Switched the team form ATS/O-U pill tones to branch on the machine outcome values (`over`/`under`) instead of display labels.
- Removed the unused `HomeBook`, `HomeLine`, `HomePriceChance`, `ConsensusLine`, `ConsensusPriceChance`, and `BestLine` fields from `BetPricingView`, along with their mapping and now-unused implied locals.
- Updated `docs/reference/routes.md`, `docs/decisions/board-and-research/research-visuals-and-trends.md`, and `docs/concepts/slips.md` to describe the unified top card, team EPA/form hero, `embedded=1` HTMX-only behavior, and expected-vs-actual on both player routes; removed the stale expected-vs-actual follow-up and clarified that both team form panels render today with `data-default-mode` carrying the Phase 4 default; wrapped the remaining long Mermaid labels so markdown formatting passes.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `PlayerResearchView` embedded mode exposes its compact metadata under `data-player-embedded-meta` and keeps the full header under `data-player-header` for standalone/plain visits.
- `BetPricingView` no longer carries home/consensus line fields; only `BestBook`/`BestPriceChance`, the snapshot books, and the full book list remain for pricing UI.

## Commit

fix(research): tighten player and team research pages

Embedded player links should not lose their header on plain visits, and the streamlined bet page must keep injury, GP, spread, and weather context without bringing back the old cards. Gate embedding on HTMX swaps, show the compact metadata line, and drop rendered-nowhere pricing fields so the templates and docs match the new page.
