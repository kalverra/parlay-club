# Phase 6: Phase 6: Remove nfelo

## Done

### Task 16: Delete `internal/ingest/nfelo`, the refresh source, `db/nfelo.go`, sandbox nfelo fixtures, and the slip nfelo chip and its glossary page entry; add a migration that drops `nfelo_games` and removes the `nfelo:projections` `sync_state` row, with migration and refresh tests.

- Deleted `internal/ingest/nfelo`, `internal/db/nfelo.go`, and the refresh projection source, including its client interface, deps field, staleness rule, and tests.
- Removed the nfelo model from `analyzer.Game`, `GameFromDB`, slip/replay loaders, the slip leg chip, the glossary entry, and the research team-context model cards.
- Added migration `0025_drop_nfelo.sql` to drop `nfelo_games` and delete the `nfelo:projections` `sync_state` row.
- Added `TestMigration0025DropNfelo` and `TestFreeSourcesRunAfterTheRetiredSourceTableIsDropped`, and updated schema-version, sandbox fixture-count, glossary, and refresh test expectations.
- Widened the auth discovery test's deadline so a loaded test runner cannot cancel the request before the fake issuer sees it.

### Task 17: Docs: remove nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and the sandbox replay reference, then run `good-vibes docs lint` and `good-vibes docs index`.

- Removed nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and `docs/reference/sandbox-replay.md`: the provider section, staleness row, schema table and DDL, fixture row, test bullet, and front-matter tags.
- Cleared the same stale references from `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`, so no current-behavior doc still promises a model chip or projection source.
- Updated the sandbox fixture counts to 100 total, 57 captured, and 25 per stage, and bumped the documented schema version to 25.
- Shortened the sandbox replay summary and replaced two non-existent `./data/*.db` literals with plain descriptions so `good-vibes docs lint` reports zero errors.
- Ran `good-vibes docs index`, which rewrote `docs/llms.txt` and the decision area files.

## Deviations

### Task 16

- The task named `db/nfelo.go` and the refresh source, but deleting them also forced the analyzer, replay, and research readers to go. Their `Nfelo` fields and copy could not compile or render once the store methods were gone, so those readers were removed in this task rather than left broken.

### Task 17

- The task named four docs, but the same dead references sat in `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`. I removed them there too, because leaving them would keep the docs advertising a source the code no longer has.
- `docs/reference/schema.md` no longer narrates migration `0006_nfelo_games.sql`, since the table it created is gone. Migration history stays in the ADRs and the migration files.
- Removing the nfelo row raised `docs/concepts/data-refresh.md` over its code-span budget, so I dropped backticks from four ordinary terms (`CSRF`, `GET`, `tzdata`, `time.Now`) instead of adding filler lines.

## Open issues

### Task 16

- The docs-only follow-up still owns nfelo references in `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, `docs/reference/sandbox-replay.md`, `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`.
- `internal/sandbox/scenario.go` still has a generic "projections" word in a comment; it does not name nfelo or read its table.

### Task 17

- `docs/reference/schema.md` says a fresh database ends at version 25 but does not list `0025_drop_nfelo.sql`; the list already skips several migration numbers.
- `good-vibes docs lint` still reports 76 warnings in unrelated docs, mostly missing ADR closed dates and the `persistence.md` front matter.

## Next-phase notes

### Task 16

- Migration version is now 25. `latestSchemaVersion` in `internal/db/migrate_test.go` and the version assertion in `internal/db/migrate_internal_test.go` moved with it.
- The sandbox registry now has 100 fixtures, 57 captured, and 25 per stage after dropping the projection fixture. Keep those counts in step if fixtures move again.
- Search for `nfelo` under `internal` and `web` now returns only migrations and migration tests, which matches the design's dead-code target.

### Task 17

- `rg -ni nfelo docs plan` now hits only ADRs under `docs/decisions/`. Migrations `0006`, `0022`, and `0025` still use the name as historical files.
- The generated `docs/llms.txt` and `docs/decisions/areas/*.txt` now carry the shortened data-sources, data-refresh, sandbox-replay, and schema summaries.
- Sandbox fixture counts are documented at 100 total, 57 captured, 43 derived, and 25 per stage; keep the prose aligned with `internal/sandbox/sandbox_test.go` if fixtures move.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/concepts/archive.md`
- `docs/concepts/data-refresh.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/data-sources.md`
- `docs/reference/sandbox-replay.md`
- `docs/reference/schema.md`
- `docs/runbooks/archive-size.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/auth/provider_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0025_drop_nfelo.sql`
- `internal/db/nfelo.go`
- `internal/db/nfelo_test.go`
- `internal/ingest/nfelo/client.go`
- `internal/ingest/nfelo/projections.go`
- `internal/ingest/nfelo/projections_test.go`
- `internal/ingest/nfelo/teams.go`
- `internal/ingest/nfelo/teams_test.go`
- `internal/ingest/nfelo/testdata/README.md`
- `internal/ingest/nfelo/testdata/historic_projected_spreads.csv`
- `internal/refresh/live_test.go`
- `internal/refresh/nfelo.go`
- `internal/refresh/nfelo_test.go`
- `internal/refresh/nflverse_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/rules.go`
- `internal/refresh/sources_test.go`
- `internal/refresh/testhelpers_test.go`
- `internal/replay/replay.go`
- `internal/replay/replay_test.go`
- `internal/replay/types.go`
- `internal/sandbox/registry.go`
- `internal/sandbox/reset.go`
- `internal/sandbox/sandbox_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `plan/data-sources.md`
- `web/static/app.css`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-16, task-17
- Verify: verify passed: test 2.5s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
