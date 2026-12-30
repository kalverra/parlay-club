---
slug: precomputed-market-eval
status: implementing
created: "2026-12-29"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T01:32:40Z"
area: evals
replaces:
    - eval-snapshot-contention
    - eval-per-game-cache
complexity: medium
risk: medium
---

# Compute the market-wide eval off the box

## Context

The Market-wide eval page shows how the app's own math held up across the whole NFL archive: Hit-chance calibration,
Price-tag efficiency, Parlay-grade ROI, and construction-linter lift. It is a docs page that only signed-in members can
open, and it is the only reader of the report it shows.

Today the server recomputes that report in the background. Whenever settled data moves — a game goes final, a final
game's summary is re-fetched, or player aliases change — the next full-page visit starts a full replay of every archived
final game on the single production instance, then stores the result in one database row.

That replay is now too big for the box it runs on:

- **It never finishes in time.** On December 29 and 30 (UTC) the server tried four rebuilds in five hours and all four
  died at the ~90-second limit (90.3–98.6s). Successful rebuilds over the last week took 85–140s, and one took 1,390s.
- **It costs users their requests.** While a rebuild runs, the one instance has one vCPU, 1 GiB of memory, and a
  four-connection read pool to share. In the same five hours, 26 requests came back as HTTP 429 with "aborted after
  waiting too long for an available instance," including seven leg deletes in a row. Memory hit 92% of the limit, CPU
  hit 86%, and the container was OOM-killed at 23:34 UTC. Page loads that should take ~70ms took 19–25s of database
  time.
- **The mitigations have a shelf life.** The team already bounded the replay (Dec 14), added a failure cooldown and a
  longer deadline (Dec 20), and added a per-game cache (Dec 20). Even with per-game caching, alias changes, version
  bumps, and full-season synthetic parlay assembly still blow past 90 seconds and 1 GiB as the archive grows each week.
- **The result is tiny.** The whole report is one row of about 146 KB, and the page only ever reads that row. All the
  expensive work happens to produce a file-sized artifact.

The instance is deliberately small and scales to zero, which is how the project wants to stay. Raising memory, adding an
instance, or keeping one warm would all cost money to solve a problem that a 146 KB artifact does not have. Meanwhile,
the project already has a nightly backup workflow that restores and verifies the live Litestream replica on a multi-vCPU
GitHub Actions runner, a deploy workflow that does the same before rollout, and a GCS bucket the production service
already reads from.

## Goals and non-goals

**Why now:** The replay now fails every time it runs, and every failure window has taken real user requests down with
it. The people hurt are friends building picks on game night, not the page's own readers.

**Goals:**

- Production never replays the archive for the Market-wide eval: no rebuild on page loads, no rebuild after a sync, no
  replay writes, and the retired eval-snapshot-failure alert is cleaned up (keeping the Cloud Run 429 alert).
- Drop the now-unused SQLite eval cache tables (`eval_snapshots` and `eval_game_cache`) and remove their storage,
  per-game cache, and background-refresh code so SQLite and Litestream snapshots reclaim the space.
- The existing nightly backup workflow computes the report off the box from the verified replica it already restores and
  uploads the ~146 KB artifact to the existing GCS bucket, keyed by eval snapshot version.
- When a deploy introduces a new eval snapshot version whose artifact does not yet exist in GCS, the deploy workflow
  computes and uploads it from its already-verified replica before draining the live service — keeping normal deploys
  fast while preventing version drift.
- In production, the Market-wide eval page loads the version-matched report from GCS lazily on first visit, caches it in
  memory with lightweight conditional revalidation, adds zero latency to normal cold starts, and shows when the numbers
  were computed without implying they are live or warming.
- Refreshing the numbers on demand takes one manual workflow dispatch (with no redeploy or Cloud Run drain), and a
  person can run the same report generation locally on a verified backup with one command.
- Local commits, `git push`, and pull-request CI stay fast, offline, and free of GCP credentials; automated tests verify
  report generation, loading, and caching against synthetic fixtures.
- Production stays as it is: one instance, 1 vCPU, 1 GiB, scale to zero, no new buckets, no new scheduled jobs, and no
  new secrets.

**Non-goals:**

- Changing the eval math, the report's contents, the page's charts, or its copy beyond the computed-at freshness note.
- Real-time updates right after a game ends. Freshness is nightly (plus manual dispatch or version-bump deploys), and
  the page says so.
- Bumping the instance size, adding an instance, keeping one warm, or moving off SQLite and Litestream.
- Adding a second process, a new scheduled job, a new bucket, or an external service that replays the archive.
- Committing generated production reports into git history or baking them into the app binary or container image.
- Retiring the offline eval CLI.
- Breaking the sandbox's Market-wide eval view (sandbox computes its small seeded history in memory without SQLite cache
  tables).
- Touching the Record Book's own replay cache, which is a different cache with different readers.

## Decision

Compute the market-wide eval report off the box in the existing nightly backup workflow (and on deploy when an eval
version bump has no artifact yet), store it in the existing GCS bucket keyed by snapshot version, and remove background
eval replay from production. Production loads the ~146 KB report lazily from GCS when someone opens the Market-wide eval
page and caches it in memory, keeping normal cold starts untouched and keeping generated artifacts out of git and the
container image.

### Before

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> WM["Settled-data watermark check"]
  WM -->|"moved"| REPLAY["Full-archive replay<br/>~90s limit, 1 vCPU, 4 read connections"]
  REPLAY --> ROW["One 146 KB report row"]
  ROW --> PAGE["Market-wide eval page"]
  REPLAY -.->|"CPU, memory, read pool"| USERS["Members picking<br/>429s, 19-25s loads, OOM kill"]
```

### After

```mermaid
flowchart LR
  BACKUP["Nightly backup workflow<br/>(or manual dispatch)"] --> RESTORE["Verified Litestream replica<br/>on runner"]
  DEPLOY["Deploy workflow<br/>(only if new version missing)"] --> RESTORE
  RESTORE --> CLI["Offline eval CLI<br/>runs on runner [new]"]
  CLI --> GCS["Existing GCS bucket<br/>versioned 146 KB report [new]"]
  GCS -->|"lazy fetch + memory cache"| PAGE["Market-wide eval page"]
  VISIT["Full-page visit"] -.->|"replay removed"| USERS["Members picking<br/>no rebuild to wait on"]
```

Why this over the obvious alternatives:

- **Bake the report into the container image during deploy.** That keeps git clean, but it slows down every runtime
  deploy and couples data freshness to code deploys — refreshing numbers after Monday Night Football would require
  rebuilding the image and draining Cloud Run. Storing the report in GCS refreshes data nightly with zero deploys or
  drains, and normal deploys stay fast.
- **Commit the report to git and check or recompute it in a `pre-push` hook.** A `pre-push` hook runs after
  `git commit`, so auto-recomputing either leaves an uncommitted file (pushing the stale commit anyway) or rewrites
  commits behind your back. Requiring GCP credentials and a production backup download on `git push` also slows down
  pushes, breaks offline work, blocks contributors or agents without prod access, and adds weekly 146 KB generated blobs
  to git history.
- **Raise the deadline, extend the per-game cache, or tune the cooldown again.** Each of those buys one more month. The
  replay grows with every completed week, and the deadline keeps losing. Moving the work off the box removes the job
  from production entirely.
- **Bump the instance or add one.** That breaks the single-writer model and the cost stance, and it still leaves a
  production box replaying an archive no user is waiting on.
- **Push the report into the running app over HTTP.** That adds a production write path, a new secret, and an admin
  endpoint. The server and runners already authenticate to the existing GCS bucket via IAM and Workload Identity.
- **Leave it in the database row and only stop the trigger.** That leaves a stale row in production that nobody can tell
  from a fresh one, and requires out-of-band database writes to refresh it.

In production, the server never runs background eval snapshot refreshes. When a member opens the Market-wide eval page,
the server reads the version-keyed report from GCS (reusing the same bucket and IAM auth the writer lease already uses)
and caches it in memory with conditional revalidation, so normal cold starts pay zero extra time and a transient GCS
error degrades cleanly to the last cached copy or empty state. Keying the object by eval snapshot version means an old
revision and a new revision never fight over incompatible formats during a rollout or rollback. Dropping the unused
`eval_snapshots` and `eval_game_cache` tables removes dead storage from SQLite and Litestream; sandbox computes its tiny
seeded history in memory, and local dev or clones can optionally read a locally generated report file.

Complexity is `medium` because the change spans several seams at once: dropping the SQLite eval cache tables and
background refresh wiring, adding a lazy GCS-backed report reader with in-memory caching and conditional revalidation,
keeping sandbox working in memory, and wiring the backup and deploy workflows to publish the report to GCS.

Risk is `medium` because a mistake shows stale or missing numbers on a page members read to judge the app's honesty
about betting math, or breaks the backup or deploy workflow. Automated tests in PR CI cover the report format, GCS
reader, caching, and fallback on synthetic fixtures, while the real-archive replay runs in the nightly backup and on
version-bump deploys (before the live revision is drained, so a failure cannot take production down).

No high-level doc declares the eval snapshot refresh, so this change amends none. The living data-refresh and docs-hub
concept docs describe the replay step and warming state and get rewritten in the same change.
