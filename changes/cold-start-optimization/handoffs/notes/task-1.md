# Task 1 notes

## Done

- `archive.Transport` now logs every call but skips storing bodies for `espn:scoreboard`, `espn:gamelog:*`, and `weather:*`; it still archives `odds:*`, `espn:summary:*`, and `espn:roster:*`.
- `Store.SaveAPIResponse` keeps only the newest `espn:summary:*` row per key in the same transaction and deletes bodies the removed rows no longer share.
- `Store.EvalWatermark` fingerprints summaries with `COALESCE(MAX(id), 0)` instead of `COUNT(*)`, so an in-place summary replacement still invalidates eval snapshots.
- Added tests in `internal/ingest/archive`, `internal/db`, and `internal/eval`, and updated the `cmd/server` wiring tests that used the scoreboard as their "archive is live" probe.

## Deviations

None.

## Open issues

- Migration `0033` still needs to remove already-archived unread sources and superseded summary rows; the write path only stops new bloat.
- The watermark string's ESPN component changes from a count to a row id, so the first refresh after deploy rebuilds the eval snapshot once.
- `cmd/server/main_test.go` no longer proves scoreboard archiving; it now probes with `odds:lines`, and both archive-count tests assert scoreboard and weather bodies are absent.

## Next-phase notes

- The migration's summary pruning must keep `MAX(id)` per summary key to match `replaceOlderSummaryResponses`, and must not delete a key's newest row.
- Orphan `api_bodies` cleanup in the migration should mirror the write path: delete a body only when no `api_responses` row points at it.
- Do not re-add `espn:scoreboard`, `espn:gamelog:*`, or `weather:*` to the archive unless a reader appears; nflverse bulk ingest stays unarchived via its own client.

## Commit

perf(db): stop archiving unread sources

The archive held scoreboard, game-log, and weather bodies that replay and eval never read, and it kept every live summary body rather than the latest one. Skipping those writes and replacing summary rows in place removes the largest source of cold-start bloat while the new `MAX(id)` watermark still invalidates eval snapshots on every summary write.
