## Done

- Updated `docs/concepts/data-refresh.md` to document `runScheduledSources` and its three concurrent lanes (`laneFast` 4-worker pool at 30s, serialized `laneWeather` at 30s, isolated `laneBulk` at 90s) across `Kick`, `RunPrefill`, and `RunOnce`.
- Documented skip-aware Open-Meteo pacing (250ms inter-request gap after executed fetches, 0ms for skipped/fresh games, disabled in sandbox).
- Documented `nflverse`'s 90s `bulkSyncTimeout` and 45s `bulkIngestTimeout` per-attempt HTTP timeout.
- Documented `retry.Transport` rules for free ingest clients (`espn`, `weather`, `nflverse`)—including `GET`-only eligibility, `429`/`5xx`/timeout retries, `Retry-After` respect, archive ordering, and immediate cancellation—while explicitly stating that metered odds clients use the non-retrying `ingestClient`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All tasks in Phase 2 are complete.

## Commit

docs(refresh): document three-lane scheduler and retries

Living docs must match the bounded concurrency, weather pacing, bulk timeout, and free-source retry behavior implemented in refresh and cmd/server so operators and planners know how cold-start refreshes protect SQLite and metered credits.
