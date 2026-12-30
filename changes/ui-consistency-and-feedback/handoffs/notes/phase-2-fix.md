# Phase 2 fix

## Done
- Let chance pills inside `.ui-ticket-cell` and `.ui-market-btn` wrap within narrow Market Table and O/U grid columns, so `52% implied` stays readable at 360px instead of clipping.
- Routed `mapBestFitCard` and `splitLineItem` through `priceChance.withoutChance()` and removed their stale `HideChance` allowlist entries, keeping the aria-labels in sync.
- Reworked `TestTicketCardClassesCompiled` to match shared pick-cell/market-button rules by selector set with whitespace-tolerant parsing, and scoped the 44px `min-height` assertion to the shared surface rule body.

## Deviations
None.

## Open issues
None.

## Next-phase notes
The shared surface rule still owns the 44px floor; future pick-cell or market-button selectors must keep sharing the same declaration body or update the test's selector groups.

## Commit
fix(web): fit chance pills and trim price builders

Keep long chance pills readable in narrow market columns and make pick-surface rules use the shared chance helper so aria labels stay accurate.
