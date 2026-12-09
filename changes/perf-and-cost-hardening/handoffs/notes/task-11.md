# Task 11

## Done

- Added stdlib-only `scripts/weekly-stats.py` that uses `gcloud auth print-access-token` to query Cloud Logging, Cloud Monitoring, and Cloud Storage for the last 7 days (configurable via `--days`) and prints a compact digest of top slow non-SSE routes (p50/p95/max + response MB), 4xx/5xx counts, cold starts, `slow sqlite` counts, paid Odds/Parlay API refresh calls, Litestream snapshot/GCS bucket size, and projected 30-day GCP spend vs. free-tier limits.
- Added `--from-fixture` and `--json` flags to `scripts/weekly-stats.py` plus unit tests in `scripts/weekly_stats_test.py` (`python3 -m unittest -v scripts/weekly_stats_test.py` passes).
- Wired `tasks.stats` in `mise.toml` (`mise run stats`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

Run `mise run stats` after the Phase 6 `us-east1` cutover to verify live Cloud Run latencies, cold starts, snapshot size, and projected monthly spend.

## Commit

feat(monitoring): add weekly GCP stats script and mise task

Adds a zero-dependency Python digest script and mise task so operators can inspect 7-day route latencies, errors, cold starts, SQLite slow queries, Litestream storage, paid API refreshes, and free-tier spend headroom on demand.
