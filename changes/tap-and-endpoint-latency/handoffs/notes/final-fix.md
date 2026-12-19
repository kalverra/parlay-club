## Commit

docs(refresh): document chunked odds write transactions

Update Failure and backoff in data-refresh.md to match the chunked 250-row UpsertOdds behavior under the background write lock while keeping fetched_at unchanged until every batch succeeds.

## What changed

- `docs/concepts/data-refresh.md`: Updated `## Failure and backoff` to distinguish single-transaction writes (most sources) from chunked 250-row `UpsertOdds` batches (`writeOdds`, `writeOddsProps`, `commitWeekLinesEnrich`) that record `fetched_at` in a short follow-up transaction only after every batch succeeds.

## Checks

- `good-vibes docs lint` — 0 errors (20 existing warnings)
