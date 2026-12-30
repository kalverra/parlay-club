# Close-out

## Overview

The market-wide eval report is now computed off the production box on GitHub Actions runners, stored as an immutable versioned object in the existing bucket, and read lazily by production. Production background replay, the SQLite eval cache tables, and the dead eval-snapshot alert are gone.

### Before

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> KICK["refresh.Service Kick"]
  KICK --> SNAP["eval.SnapshotCache<br/>full-archive replay, ~90s limit"]
  SNAP <--> GAME[("SQLite: eval_game_cache")]
  SNAP --> ROW[("SQLite: eval_snapshots<br/>one ~146 KB row")]
  ROW --> PAGE["GET /docs/market-eval"]
  SNAP -.->|"1 vCPU, 1 GiB, 4 read connections"| USERS["Members picking<br/>429s, slow loads, OOM kill"]
```

### After

```mermaid
flowchart LR
  subgraph Runners["GitHub Actions runners"]
    BACKUP["backup.yml<br/>nightly or manual dispatch"] --> RESTORE["Verified Litestream replica"]
    DEPLOY["deploy.yml<br/>only when version prefix is empty"] --> RESTORE
    RESTORE --> CLI["cmd/eval --format snapshot"]
    CLI --> GCS[("gs://$BUCKET/eval/market-eval-vN/<timestamp>.json")]
  end

  subgraph Prod["Cloud Run (1 vCPU, 1 GiB, scale to zero)"]
    PAGE["GET /docs/market-eval"] --> RC["eval.ReportCache<br/>in-memory, 15m TTL, singleflight"]
    RC -->|"lazy prefix list + media GET"| GCS
    REFRESH["refresh.Service<br/>no eval refresh"] -.-> SQLITE[("SQLite<br/>eval cache tables dropped")]
  end

  subgraph Local["Local dev, clone, sandbox"]
    FILE["EVAL_REPORT_FILE (dev/clone)"] --> RC_LOCAL["eval.ReportCache<br/>FileReportSource"]
    SBX["sandboxRuntime"] -->|"ComputeInMemory"| RC_SANDBOX["eval.ReportCache"]
  end
```

## Consequences

- **Easier:** Production no longer replays the archive in the request path, so game-night traffic does not share the single instance with a ~90s replay; refreshing numbers takes one dispatch of the backup workflow; reproducing a report locally takes one command (`mise run eval-report`); sandbox and clones work without SQLite eval tables; version-prefixed objects let old and new revisions coexist during rollouts and rollbacks; dropping the two tables removes dead data from SQLite and Litestream snapshots.
- **Harder:** Freshness now follows the backup workflow, a manual dispatch, or a version-bump deploy rather than the next settled-data change, so the report can lag by a day; investigating eval numbers means reading a GCS object or generating a local report instead of querying a database row; the runtime reader carries GCS auth, list pagination, caching, and fallback behavior; a new `SnapshotVersion` makes the deploy workflow replay the real archive before draining, and blocks the deploy if that replay fails.
- **Revisit:** Objects accumulate under `eval/` at roughly 146 KB/day (~53 MB/year) with no lifecycle rule; the starter-bases latency regression budget was widened to 200ms/300ms for parallel package runs; the "refreshed nightly" label may read slightly stale after a manual dispatch or version-bump deploy refreshes the report sooner.

## Alternatives considered

- **Bake the report into the container image.** Keeps git clean, but slows every runtime deploy and ties data freshness to deploys and Cloud Run drains; GCS lets numbers refresh nightly with no deploy.
- **Commit the report to git or recompute it in a `pre-push` hook.** Breaks offline and credential-less pushes, slows pushes, adds generated blobs to history, and a hook cannot cleanly update the commit being pushed.
- **Tune the replay deadline, cooldown, or per-game cache again.** The replay grows every week and already outran the 90s limit, so another tune only buys time.
- **Bump the instance or add one.** Breaks the single-instance stance, costs money, and leaves production replaying an archive no user is waiting on.
- **Have runners push the report into the running app over HTTP.** Adds a production write path, a new secret, and an admin endpoint; runners and the server already reach the bucket through existing IAM.
- **Stop the trigger but leave the database row.** Leaves a stale row indistinguishable from a fresh report and requires out-of-band writes to update.
- **Keep `eval_snapshots` in SQLite alongside GCS.** Leaves dead rows and two competing storage systems; the tables have no other reader.
- **Overwrite one mutable object per version.** The deploy identity has object-create rights but not overwrite/delete, and timestamped immutable objects preserve history and make the object name the cache validator without IAM changes.
- **Use the full GCP SDK for GCS.** The metadata-server token client already used by the writer lease covers the small list/GET surface without adding a heavy dependency.

## Implementation notes

- The monitoring retirement originally sat in a later phase, but the refresh log line was already gone, so the metric, policy, dashboard tile, and guard tests were pulled into the earlier phase; retired names go through `deploy/monitoring/retired.json` so `apply.sh` deletes live resources (policies drop from 11 to 10).
- Sandbox saved-state restart needed `ComputeInMemory` in addition to bootstrap and reset, otherwise an Air restart left `/docs/market-eval` empty until the next reset.
- Final-gate fixes caught two runtime edges: GCS prefix listing now follows `nextPageToken` across pages (stopping at the first page would silently freeze the served report), and the shared cache refresh runs under `context.WithoutCancel` so one visitor navigating away cannot fail waiters or trip error backoff. Both have regression tests.
- The backup workflow splits report-publication failures into their own GitHub issue, guarded by `failure()` and the publish step outcome, so the replica-recovery issue stays reserved for restore and backup failures.
- Migration `0050` drops both tables without `VACUUM`; SQLite reuses freed pages and later writes or compaction reclaim the file space, avoiding a blocking startup migration.
- The starter-bases latency regression guard no longer asserts the 15ms uncached target; its wall-clock budget is 200ms local and 300ms CI after parallel package contention produced 62ms samples, though it still catches order-of-magnitude regressions.
- Limits: the first `/docs/market-eval` visit after a cold start pays the GCS list/download latency (5s request timeout), while normal cold starts pay nothing; transient GCS errors serve the last cached report or the unavailable state until backoff clears; `EVAL_REPORT_FILE` is rejected in production; deploy seeding runs only when a verified replica exists and the version prefix is empty; the sandbox report lives only in memory and is rebuilt on startup.

## Follow-ups

- Apply monitoring changes to live GCP with `deploy/monitoring/apply.sh` so the retired `parlay_eval_snapshot_failures` metric and `Parlay Club — Eval Snapshot Failures` policy are deleted and the 10-alert dashboard is published.
- After merge, dispatch `backup.yml` (or let the next version-bump deploy seed the prefix) and verify `gs://$BUCKET/eval/market-eval-<version>/<timestamp>.json` exists and `/docs/market-eval` serves it with no eval-refresh log lines.
- Consider adding a GCS lifecycle rule on the `eval/` prefix to expire or cap old timestamped reports.
