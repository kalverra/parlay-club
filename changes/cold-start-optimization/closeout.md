# Close-out

## Overview

```mermaid
flowchart LR
  SCAN["Bots & Scanners<br/>(/wp-*, /.env, /.git*, *.php)"] -->|"blocked (403, runbook)"| CF["Cloudflare WAF"]
  USER["Club Members"] --> CF --> CR["Cloud Run cold start<br/>(explicit restore + integrity check)"]
  CR -->|"L9 (2h/12h) + flat L1/L2 (15m/1h)"| GCS[("GCS Litestream replica<br/>(target <200 MiB)")]
  APP["Refresh & Syncs"] -->|"scoped archive, replace-latest summaries,<br/>active nflverse, no live-line churn,<br/>pruned settled weeks"| DB[("parlay.db<br/>(target ~15-20 MB post-VACUUM)")]
  DB -->|"smaller L0 on cold start + LTX deltas"| GCS
```

## Consequences

- **Easier:** Keeping `parlay.db` small over a full season without manual archive purges. Unread ESPN and weather
  responses skip persistence, `espn:summary:*` replaces in place with a monotonic `MAX(id)` eval watermark,
  `rowsForLines` stops writing live-line churn at kickoff, retired `nflverse` players are filtered out on ingest, and
  settled prior-week `odds` rows and `games.injuries_json` prune automatically.
- **Easier:** Keeping the GCS Litestream replica bounded and eliminating the 24-hour cold-start sawtooth by dropping
  the `24h` L3 tier (`levels: [15m, 1h]`) and tightening snapshots (`2h` interval, `12h` retention).
- **Easier:** Stopping bot and scanner probes from waking Cloud Run using the documented free-tier Cloudflare WAF rule.
- **Harder:** Inspecting past `espn:scoreboard`, `espn:gamelog:*`, `weather:*`, or intermediate live `espn:summary:*`
  payloads—they still log timing and status, but bodies are no longer stored in SQLite.
- **Harder:** Reading historical odds or injury blocks directly from `odds` or `games.injuries_json` after a prior week
  settles (Record Book replay and Market-wide eval remain intact because they read from `api_responses`).
- **Harder:** Reclaiming disk pages after migration `0033` still requires a manual scale-to-zero, local `VACUUM`, and
  Litestream replica reseed because SQLite `VACUUM` cannot run inside a migration transaction.
- **Revisit:** `espn:roster:*` still appends on every fetch after migration `0033`, so `parlay.db` will grow slowly
  with roster polls. Also verify real post-cutover DB size, GCS bucket size, and cold-start latency in production.

## Alternatives considered

- **Cloud Run `min-instances=1`:** Eliminates cold starts outright, but adds ~$15–30/month in idle compute and breaks
  the free-tier budget.
- **Externalizing `api_responses` / `api_bodies` to a second DB or object store:** Shrinks the hot SQLite file, but
  adds a second persistence path and complicates sandbox and replay tooling when in-DB pruning already cuts ~85–90%.
- **`litestream replicate -restore-if-db-not-exists` to avoid cold-start L0 uploads:** Tested locally on Litestream
  0.5.20; a restored file has no local WAL (`wal salt reset`), so Litestream still uploads a full-database L0 on first
  sync while skipping `-integrity-check quick`. Keeping explicit restore + integrity check and shrinking both the DB
  and compaction window was safer and equally fast.
- **Removing `-integrity-check quick` from startup:** Saves only ~76 ms while giving up startup corruption detection.
- **GCS lifecycle deletion rules on Litestream prefixes:** Deleting LTX objects outside Litestream risks breaking the
  restore chain.
- **Keeping `EvalWatermark` on `COUNT(*)` for summaries:** Replacing `espn:summary:*` rows in place leaves the row
  count unchanged and would serve stale `eval_snapshots`; switched to `COALESCE(MAX(id), 0)` instead.

## Implementation notes

- **Cold-start full-DB L0 remains:** Contrary to the proposal's hope for `-restore-if-db-not-exists`, every cold start
  still uploads one full-database L0 on first sync. The speedup comes from shrinking that L0 from ~125 MiB to ~15–20 MB
  and compacting it away within the `15m` / `1h` levels and `2h` / `12h` snapshot window. An instance that exits before
  a 15-minute compaction boundary leaves its L0 for the next instance to compact.
- **Migration `0033` roster bound:** Retained roster rows use strictly pre-kickoff timestamps (`fetched_at < kickoff`)
  across both ESPN-ID and team-abbreviation keys (plus the latest snapshot per team overall), matching
  `replay.LoadArchivedGameRoster`, which rejects snapshots fetched at or after kickoff.
- **Migration `0033` vs. ongoing settled-week pruning:** Migration `0033` prunes `odds` and `games.injuries_json` for
  each `FINAL` game in prior weeks individually, while ongoing `Store.PruneSettledWeeks` waits until every game in a
  prior week is `FINAL` (a postponed game holds that week's rows until played). Current-week games and `boxscore_json`
  stay untouched in both paths.
- **One-time eval cache rebuild:** Changing `EvalWatermark` from a count to `MAX(id)` alters the watermark string once
  after deploy, triggering a single rebuild of `eval_snapshots`.
- **Started-game line guard side effects:** `rowsForLines` also feeds lock-time enrichment, so started games no longer
  receive new `odds` rows there either. Separately, `syncOdds` triggers The Odds API fallback whenever the primary
  source yields zero rows, so a primary board quoting only already-started games while later games remain open can
  still trigger a fallback fetch.
- **NFLverse prune trust boundary:** `PruneNFLversePlayers` ignores an empty player list and keeps `last_season = 0`
  rows, but trusts any non-empty CSV—a truncated upstream `players.csv` would temporarily drop crosswalk rows until the
  next good sync restores them.
- **Synthetic migration dry run only:** No restored production replica was available in the worktree. Migration `0033`
  was benchmarked on a 112 MB synthetic prod-shaped DB (~0.15 s migration, 9.2 MB post-`VACUUM`, `PRAGMA
  integrity_check` passed) rather than the live 142 MB copy.

## Follow-ups

- Dry-run migration `0033` and `VACUUM` against a restored copy of the live production database before deploy,
  confirming DB size drops under 20 MB and Record Book replay and Market-wide eval produce identical grades.
- After deploy, run the one-time Cloud Run scale-to-zero, local `VACUUM`, and Litestream replica reseed checklist in
  `docs/runbooks/deploy.md`, then verify the GCS bucket drops under 200 MiB and p50/p90 cold starts settle at ~2–4 s.
- Configure the documented free-tier Cloudflare WAF Custom Rule from `docs/runbooks/custom-domain.md` in Cloudflare
  and verify scanner paths (`/wp-*`, `/.env`, `/.git*`, `*.php`) return 403 at the edge without waking Cloud Run.
- Add ongoing `espn:roster:*` archive compaction (retaining pre-kickoff game snapshots plus the latest row per team) if
  roster polls cause `parlay.db` to grow noticeably over a season.
- Narrow the `syncOdds` fallback check so a primary board that only quotes already-started games does not trigger a
  paid The Odds API fallback when later games remain open.
