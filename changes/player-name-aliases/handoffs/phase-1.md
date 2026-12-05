# Phase 1: Phase 1: Parse and store nflverse player name aliases

## Done

### Task 1: Extend `nflverse.Player` and `parsePlayers` in `internal/ingest/nflverse/players.go` using `parseCSVWithOptional` to read `first_name`, `common_first_name`, `football_name`, and `last_name`, with unit tests against `testdata/players.csv` verifying `Chig Okonkwo` / `Chigoziem` fields and backward compatibility when optional columns are absent.

- Extended `nflverse.Player` in `internal/ingest/nflverse/players.go` with `FirstName`, `CommonFirstName`,
  `FootballName`, and `LastName`.
- Updated `parsePlayers` to use `parseCSVWithOptional` and `optionalCell` for `first_name`, `common_first_name`,
  `football_name`, and `last_name`.
- Added assertions in `TestPlayersParsesSavedFixture` verifying `Chig Okonkwo` (`00-0037809`) parses `Chigoziem`,
  `Chig`, `Chigoziem`, and `Okonkwo` from `testdata/players.csv`.
- Added `TestPlayersWithoutOptionalNameColumns` in `internal/ingest/nflverse/nflverse_test.go` to verify backward
  compatibility when the optional columns are absent.

### Task 2: Add migration `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` and `idx_nflverse_player_aliases_norm`, implement `NFLversePlayerAlias`, `UpsertNFLversePlayerAliases`, and `NFLversePlayerAliasesForESPNIDs` in `internal/db/nflverse.go`, update `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, and `docs/reference/schema.md`, and add idempotency and query tests in `internal/db/nflverse_test.go`.

- Added `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` keyed by
  `(espn_id, norm_name)` and `idx_nflverse_player_aliases_norm` on `norm_name`.
- Added `NFLversePlayerAlias`, `Store.UpsertNFLversePlayerAliases`, and `Store.NFLversePlayerAliasesForESPNIDs` to
  `internal/db/nflverse.go`.
- Updated `internal/db/migrate_test.go`, `internal/db/migrate_internal_test.go` (`TestMigration0002PreservesData`),
  `internal/sandbox/reset.go`, and `docs/reference/schema.md` for schema version 28 and `nflverse_player_aliases`.
- Added `TestMigration0028PlayerNameAliases` in `internal/db/migrate_test.go` and
  `TestUpsertNFLversePlayerAliasesIdempotentAndQuery` in `internal/db/nflverse_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`nflverse.Player` now exposes `FirstName`, `CommonFirstName`, `FootballName`, and `LastName` for alias generation in
`internal/refresh/nflverse.go`.

### Task 2

`db.NFLversePlayerAlias`, `Store.UpsertNFLversePlayerAliases`, and `Store.NFLversePlayerAliasesForESPNIDs` are ready for
`BatchPlayerResolver.WithAliases` in Phase 2 and `syncNFLverse` in Phase 3.

## Files touched

- `docs/decisions/analyzer/analyzer.md`
- `docs/decisions/analyzer/clean-slate-grading.md`
- `docs/decisions/analyzer/deepen-signal-loader.md`
- `docs/decisions/analyzer/grade-highlights.md`
- `docs/decisions/analyzer/leg-value-tags.md`
- `docs/decisions/analyzer/nflverse-signals.md`
- `docs/decisions/analyzer/parlay-combo-warnings.md`
- `docs/decisions/analyzer/replaced/grading-model-v2.md`
- `docs/decisions/analyzer/replaced/injury-aware-grading.md`
- `docs/decisions/analyzer/replaced/leg-fit-grades.md`
- `docs/decisions/analyzer/replaced/market-grounded-grades.md`
- `docs/decisions/analyzer/replaced/nfelo-signals.md`
- `docs/decisions/analyzer/replaced/one-parlay-grade.md`
- `docs/decisions/analyzer/replaced/parlay-aware-grades.md`
- `docs/decisions/analyzer/replaced/slip-build-grades.md`
- `docs/decisions/analyzer/sharp-book-grading.md`
- `docs/decisions/analyzer/unify-analyzer-evaluation.md`
- `docs/decisions/areas/analyzer.txt`
- `docs/decisions/areas/auth-and-groups.txt`
- `docs/decisions/areas/board-and-research.txt`
- `docs/decisions/areas/evals.txt`
- `docs/decisions/areas/export.txt`
- `docs/decisions/areas/infra-and-dev.txt`
- `docs/decisions/areas/odds-and-refresh.txt`
- `docs/decisions/areas/slips.txt`
- `docs/decisions/areas/ui-and-notifications.txt`
- `docs/decisions/auth-and-groups/foundation.md`
- `docs/decisions/auth-and-groups/google-oauth.md`
- `docs/decisions/auth-and-groups/groups.md`
- `docs/decisions/board-and-research/bet-browsing-and-research-ux.md`
- `docs/decisions/board-and-research/canonical-player-identity.md`
- `docs/decisions/board-and-research/deepen-pick-board.md`
- `docs/decisions/board-and-research/dk-fd-board-and-lines.md`
- `docs/decisions/board-and-research/dynamic-line-tracking.md`
- `docs/decisions/board-and-research/game-first-board.md`
- `docs/decisions/board-and-research/last-five-chart-context.md`
- `docs/decisions/board-and-research/leg-research-revamp.md`
- `docs/decisions/board-and-research/logos-and-portraits.md`
- `docs/decisions/board-and-research/pick-board-performance.md`
- `docs/decisions/board-and-research/pick-board-ux.md`
- `docs/decisions/board-and-research/player-research-qol.md`
- `docs/decisions/board-and-research/props-research.md`
- `docs/decisions/board-and-research/research-explorer-view.md`
- `docs/decisions/board-and-research/rush-rec-yards-prop.md`
- `docs/decisions/board-and-research/selection-player-identity.md`
- `docs/decisions/board-and-research/single-standard-prop-line.md`
- `docs/decisions/board-and-research/slate-and-lines.md`
- `docs/decisions/evals/deepen-eval-fidelity.md`
- `docs/decisions/evals/grading-evals.md`
- `docs/decisions/evals/replaced/grading-results.md`
- `docs/decisions/evals/replaced/market-wide-grading-eval.md`
- `docs/decisions/evals/unify-eval-cache-invalidation.md`
- `docs/decisions/evals/unify-signal-and-archive-seam.md`
- `docs/decisions/export/export-deep-links.md`
- `docs/decisions/export/export-links-reliability.md`
- `docs/decisions/export/export-to-sportsbook.md`
- `docs/decisions/infra-and-dev/deploy-readiness.md`
- `docs/decisions/infra-and-dev/gcp-cost-optimization.md`
- `docs/decisions/infra-and-dev/history-and-deploy.md`
- `docs/decisions/infra-and-dev/hot-reload-dev.md`
- `docs/decisions/infra-and-dev/local-sunday-sandbox.md`
- `docs/decisions/infra-and-dev/sandbox-real-week-and-controls.md`
- `docs/decisions/infra-and-dev/scale-cloud-run-instance.md`
- `docs/decisions/odds-and-refresh/archive-storage-optimization.md`
- `docs/decisions/odds-and-refresh/draftkings-links.md`
- `docs/decisions/odds-and-refresh/first-sunday-visit-prefill.md`
- `docs/decisions/odds-and-refresh/parlay-api.md`
- `docs/decisions/odds-and-refresh/raw-response-archive.md`
- `docs/decisions/odds-and-refresh/reduce-odds-api-reliance.md`
- `docs/decisions/odds-and-refresh/seamless-live-updates.md`
- `docs/decisions/odds-and-refresh/sunday-odds-prefill.md`
- `docs/decisions/slips/dedicated-live-view.md`
- `docs/decisions/slips/dynamic-nfl-schedule-slips.md`
- `docs/decisions/slips/grading-record-book.md`
- `docs/decisions/slips/group-landing-overview.md`
- `docs/decisions/slips/implied-chance-display.md`
- `docs/decisions/slips/injury-protection-math.md`
- `docs/decisions/slips/live-game-ux.md`
- `docs/decisions/slips/live-parlay-progress.md`
- `docs/decisions/slips/one-off-slip-flow.md`
- `docs/decisions/slips/record-book-tags-and-member-history.md`
- `docs/decisions/slips/share-parlay.md`
- `docs/decisions/slips/slip-creation-ux.md`
- `docs/decisions/slips/slip-finalize-and-placed.md`
- `docs/decisions/slips/slips-live.md`
- `docs/decisions/slips/thursday-and-multi-slips.md`
- `docs/decisions/slips/weekly-pick-flow.md`
- `docs/decisions/ui-and-notifications/faq-docs-view.md`
- `docs/decisions/ui-and-notifications/in-app-bug-reports.md`
- `docs/decisions/ui-and-notifications/notifications-prompt-and-alerts.md`
- `docs/decisions/ui-and-notifications/pwa-push.md`
- `docs/decisions/ui-and-notifications/site-themes.md`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0028_player_name_aliases.sql`
- `internal/db/nflverse.go`
- `internal/db/nflverse_test.go`
- `internal/ingest/nflverse/nflverse_test.go`
- `internal/ingest/nflverse/players.go`
- `internal/sandbox/reset.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix reused, generate reused, lint reused, test 1.3s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
