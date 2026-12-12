# Phase 1: Phase 1: Scoped archiving, monotonic eval watermark, and live-line write guard

## Done

### Task 1: Filter `internal/ingest/archive/transport.go` to skip persisting `espn:scoreboard`…

- `archive.Transport` now logs every call but skips storing bodies for `espn:scoreboard`, `espn:gamelog:*`, and `weather:*`; it still archives `odds:*`, `espn:summary:*`, and `espn:roster:*`.
- `Store.SaveAPIResponse` keeps only the newest `espn:summary:*` row per key in the same transaction and deletes bodies the removed rows no longer share.
- `Store.EvalWatermark` fingerprints summaries with `COALESCE(MAX(id), 0)` instead of `COUNT(*)`, so an in-place summary replacement still invalidates eval snapshots.
- Added tests in `internal/ingest/archive`, `internal/db`, and `internal/eval`, and updated the `cmd/server` wiring tests that used the scoreboard as their "archive is live" probe.

### Task 2: Guard `rowsForLines` in `internal/refresh/sources.go` to skip games where…

- `rowsForLines` in `internal/refresh/sources.go` now skips any matched game whose status is not `db.GameScheduled` or whose kickoff is not after `now`, so a slate fetch only writes lines for games still ahead.
- Free event matching still records `OddsEventID` for started games; only the paid line rows stop updating.
- Added `TestRowsForLinesSkipsGamesThatHaveStarted` (scheduled included; live, final, and at-kickoff excluded) and `TestSyncOddsDoesNotRewriteStartedGames` (stored pre-kickoff line keeps its price and `FetchedAt` while the upcoming game gets a new row).
- Updated odds fixtures in `internal/refresh` to use a new `scheduledGame` helper instead of the live `storedGame`, and adjusted `TestRunOnceWaitsForEverySource` to expect no rows for its started game.

## Deviations

None.

## Open issues

### Task 1

- Migration `0033` still needs to remove already-archived unread sources and superseded summary rows; the write path only stops new bloat.
- The watermark string's ESPN component changes from a count to a row id, so the first refresh after deploy rebuilds the eval snapshot once.
- `cmd/server/main_test.go` no longer proves scoreboard archiving; it now probes with `odds:lines`, and both archive-count tests assert scoreboard and weather bodies are absent.

### Task 2

- `rowsForLines` is also used by `enrichWeekLinesForMarkets`, so lock-time enrichment no longer refreshes lines for a game once it starts. That matches the design's "no live-line churn" intent but is worth knowing when debugging missing links on a started game.
- The `fallback` decision in `syncOdds` still treats zero primary rows as a reason to buy The Odds API lines. A primary board that quotes only started games could still trigger a fallback purchase while later games remain open.

## Next-phase notes

### Task 1

- The migration's summary pruning must keep `MAX(id)` per summary key to match `replaceOlderSummaryResponses`, and must not delete a key's newest row.
- Orphan `api_bodies` cleanup in the migration should mirror the write path: delete a body only when no `api_responses` row points at it.
- Do not re-add `espn:scoreboard`, `espn:gamelog:*`, or `weather:*` to the archive unless a reader appears; nflverse bulk ingest stays unarchived via its own client.

### Task 2

- Migration `0033` deletes `odds` rows for prior-week `FINAL` games; current-week started games keep their last pre-kickoff rows until the week settles, which is expected under this guard.
- Do not add status-based filtering elsewhere in `writeOdds`: matches and sync bookkeeping must keep running for every game in the slate so stale fetches and credit floors stay accurate.

## Files touched

- `cmd/server/main_test.go`
- `internal/db/archive.go`
- `internal/db/archive_keys.go`
- `internal/db/archive_test.go`
- `internal/db/eval_snapshots.go`
- `internal/db/eval_snapshots_test.go`
- `internal/eval/cache_test.go`
- `internal/ingest/archive/transport.go`
- `internal/ingest/archive/transport_test.go`
- `internal/refresh/publish_test.go`
- `internal/refresh/refresh_test.go`
- `internal/refresh/run_test.go`
- `internal/refresh/sources.go`
- `internal/refresh/sources_test.go`
- `web/static/app.css`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, lint 4.3s, test 4.8s; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
