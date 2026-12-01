# Task 17 handoff

## Done

- Removed nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and `docs/reference/sandbox-replay.md`: the provider section, staleness row, schema table and DDL, fixture row, test bullet, and front-matter tags.
- Cleared the same stale references from `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`, so no current-behavior doc still promises a model chip or projection source.
- Updated the sandbox fixture counts to 100 total, 57 captured, and 25 per stage, and bumped the documented schema version to 25.
- Shortened the sandbox replay summary and replaced two non-existent `./data/*.db` literals with plain descriptions so `good-vibes docs lint` reports zero errors.
- Ran `good-vibes docs index`, which rewrote `docs/llms.txt` and the decision area files.

## Deviations

- The task named four docs, but the same dead references sat in `docs/concepts/archive.md`, `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, `docs/guides/local-dev.md`, `docs/runbooks/archive-size.md`, and `plan/data-sources.md`. I removed them there too, because leaving them would keep the docs advertising a source the code no longer has.
- `docs/reference/schema.md` no longer narrates migration `0006_nfelo_games.sql`, since the table it created is gone. Migration history stays in the ADRs and the migration files.
- Removing the nfelo row raised `docs/concepts/data-refresh.md` over its code-span budget, so I dropped backticks from four ordinary terms (`CSRF`, `GET`, `tzdata`, `time.Now`) instead of adding filler lines.

## Open issues

- `docs/reference/schema.md` says a fresh database ends at version 25 but does not list `0025_drop_nfelo.sql`; the list already skips several migration numbers.
- `good-vibes docs lint` still reports 76 warnings in unrelated docs, mostly missing ADR closed dates and the `persistence.md` front matter.

## Next-phase notes

- `rg -ni nfelo docs plan` now hits only ADRs under `docs/decisions/`. Migrations `0006`, `0022`, and `0025` still use the name as historical files.
- The generated `docs/llms.txt` and `docs/decisions/areas/*.txt` now carry the shortened data-sources, data-refresh, sandbox-replay, and schema summaries.
- Sandbox fixture counts are documented at 100 total, 57 captured, 43 derived, and 25 per stage; keep the prose aligned with `internal/sandbox/sandbox_test.go` if fixtures move.

## Commit

Remove nfelo from the living docs

nfelo no longer shapes grades, the pick board, or refresh, so its provider page, staleness row, schema section, and sandbox fixture only misled readers. The docs now describe the sources the code actually runs.
