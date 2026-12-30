## Done

- Changed `preserveUnavailableFeeds` to take `nflverseOptionalFeeds` and read availability flags inside, removing the positional boolean call site.
- Extended `TestSyncNFLverseFFOpportunityFailsSoftAndKeepsCarryShareCPOE` to cover fresh failure, recovery with seeded expected-opportunity values (including `ExpPassInts`), and preservation across a later feed failure.
- Kept stored expected-opportunity and Next Gen Stats columns intact whenever a fail-soft feed errors during sync.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can rely on nullable NGS columns and expected-opportunity fields surviving a transient feed error on a later sync.

## Commit

fix(refresh): preserve optional feed values

A failed fail-soft feed previously overwrote stored columns with zeroes or NULLs. Reading availability from the feed bundle and covering expected-opportunity recovery keeps stored values intact across transient outages.
