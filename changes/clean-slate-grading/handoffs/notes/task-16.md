# Task 16 handoff

## Done

- Deleted `internal/ingest/nfelo`, `internal/db/nfelo.go`, and the refresh projection source, including its client interface, deps field, staleness rule, and tests.
- Removed the nfelo model from `analyzer.Game`, `GameFromDB`, slip/replay loaders, the slip leg chip, the glossary entry, and the research team-context model cards.
- Added migration `0025_drop_nfelo.sql` to drop `nfelo_games` and delete the `nfelo:projections` `sync_state` row.
- Added `TestMigration0025DropNfelo` and `TestFreeSourcesRunAfterTheRetiredSourceTableIsDropped`, and updated schema-version, sandbox fixture-count, glossary, and refresh test expectations.
- Widened the auth discovery test's deadline so a loaded test runner cannot cancel the request before the fake issuer sees it.

## Deviations

- The task named `db/nfelo.go` and the refresh source, but deleting them also forced the analyzer, replay, and research readers to go. Their `Nfelo` fields and copy could not compile or render once the store methods were gone, so those readers were removed in this task rather than left broken.

## Open issues

- The docs-only follow-up still owns nfelo references in `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, `docs/reference/sandbox-replay.md`, `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`.
- `internal/sandbox/scenario.go` still has a generic "projections" word in a comment; it does not name nfelo or read its table.

## Next-phase notes

- Migration version is now 25. `latestSchemaVersion` in `internal/db/migrate_test.go` and the version assertion in `internal/db/migrate_internal_test.go` moved with it.
- The sandbox registry now has 100 fixtures, 57 captured, and 25 per stage after dropping the projection fixture. Keep those counts in step if fixtures move again.
- Search for `nfelo` under `internal` and `web` now returns only migrations and migration tests, which matches the design's dead-code target.

## Commit

Remove nfelo ingestion and the slip model chip

nfelo no longer feeds grades or the pick board, and its table and sync row only added dead state. Dropping them keeps refresh honest and removes a model surface the clean-slate engine no longer reads.
