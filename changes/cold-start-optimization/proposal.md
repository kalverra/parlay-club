---
slug: cold-start-optimization
status: implementing
created: "2026-12-12"
area: infra-and-dev
complexity: medium
risk: high
---

# Cold-start optimization and archive compaction

## Context

Cloud Run cold starts on `parlay-club` (`us-east1`) took **4.4s–28.2s** across 54 scale-to-zero wake-ups from Dec 9–12,
2026 (**p50: 15.4s, p90: 24.3s, max: 28.2s**). The Go server itself boots in under 0.1s; 99% of the delay happens before
the server starts, driven by three compounding issues confirmed in production logs, the GCS bucket, and a restored copy
of the live database:

- **Bloated archive and stale historical rows inside the hot SQLite file (142 MB total):**
  - `api_bodies` + `api_responses` hold **115.5 MB (81% of the database)**, yet only **5.1 MB** is metered odds data
    (`odds:lines`, `odds:props`, `odds:theoddsapi`). The rest is unread or superseded ESPN data: **58.2 MB** of
    intermediate 20-second live `espn:summary` polls (1,950 unique bodies, while eval only reads the single latest
    summary per game), **17.6 MB** of `espn:scoreboard` (zero readers), **14.3 MB** of superseded `espn:roster`
    snapshots, and **0.4 MB** of `espn:gamelog` and `weather` (zero readers).
  - `odds` + its index hold **12.1 MB** (`74,856` rows), of which **69,662 rows (93%) belong to `FINAL` games** even
    though Record Book replay and Market-wide eval read pre-kickoff odds from `api_responses`.
  - `nflverse_player_ids` and `nflverse_player_aliases` hold **3.6 MB** (`18,319` players and `21,945` aliases, mostly
    retired historical players from `players.csv`), `lost_and_found` holds **2.9 MB** of leftover Nov 30 recovery rows,
    and `games` holds **0.9 MB** of `injuries_json` across completed games. By contrast, `-integrity-check quick` takes
    only 76 ms.
- **Litestream 24-hour L1 sawtooth and 2.49 GiB GCS bucket:** On every cold start, `litestream restore` writes
  `/data/parlay.db` without local LTX tracking state, so `litestream replicate` logs `detected database behind replica`
  and uploads a full **125 MiB** L0/L1 file (versus 0.8–3.8 MiB during warm traffic). Compaction then copies those full
  snapshots up three intermediate levels (`15m`, `1h`, `24h`) plus the `24h` L9 snapshot—leaving
  **21 full-DB copies (2.49 GiB across 34 objects)** in GCS. Each cold start adds +1.7s–2.0s to the next boot until the
  next 24h L9 snapshot collapses the chain.
- **Bot and scanner wake-ups feeding the sawtooth:** More than half of the week's cold-start triggers were
  unauthenticated probes (`27x 302 /`, `/.git/*`, `/.env`, `/wp-includes/*`, `/xmlrpc.php`, `/wp-login.php`). Each bot
  wake-up burns a cold start and triggers another full-DB L1 upload, slowing down the next real user's visit.

## Goals and non-goals

**Why now:** Real users routinely wait 15–28 seconds on a cold visit, live `espn:summary` polling adds tens of megabytes
each game week, and the Litestream bucket is already at 2.49 GiB (halfway to the 5 GiB GCS Always Free cap) days after
the Dec 9 vacuum.

**Goals:**

- Shrink the hot SQLite database from **142 MB to under 20 MB** (~85–90% reduction) and vacuum production once by:
  - stopping archival of unread sources (`espn:scoreboard`, `espn:gamelog`, `weather`) and retaining only the latest
    `espn:summary` per game and pre-kickoff `espn:roster` snapshots needed by replay/eval;
  - pruning `odds` rows and `games.injuries_json` on prior-week `FINAL` games once settled, and skipping already-started
    games when writing slate game lines so live-line churn is never written into `odds`;
  - filtering `nflverse` `players.csv` on ingest to active/recent-season players instead of all historical NFL players;
  - dropping the leftover `lost_and_found` table.
- Eliminate the 24-hour cold-start sawtooth and shrink the GCS bucket from **2.49 GiB to under 200 MiB** so p50 and p90
  cold starts stay under **~2–4 seconds** by flattening Litestream's compaction levels (dropping the redundant `24h` L3
  tier), tightening `snapshot.interval` and `retention`, and testing `litestream replicate -restore-if-db-not-exists` to
  avoid cold-start full-DB L0 re-uploads.
- Keep Record Book replay and Market-wide eval 100% intact (preserving all `odds:*` archive rows, latest final
  `espn:summary` per game, and pre-kickoff `espn:roster` snapshots, and keeping the eval cache watermark monotonic when
  summary rows are replaced).
- Document a zero-cost Cloudflare WAF rule set to block common scanner paths (`/wp-*`, `/xmlrpc.php`, `/.env`, `/.git*`,
  `*.php`) at the edge before they wake Cloud Run.

**Non-goals:**

- Keeping a Cloud Run `min-instances=1` warm container (breaks the free-tier budget).
- Moving `api_responses` / `api_bodies` out of SQLite into a second database or external object store (shrinking the
  in-DB archive and stale rows by ~85–90% solves the size problem without adding a second storage system).
- Removing `-integrity-check quick` from startup (measured at 76 ms—negligible compared to GCS download time, and worth
  keeping for corruption safety).
- Adding GCS bucket lifecycle deletion rules on Litestream prefixes (deleting LTX files outside Litestream risks
  breaking the restore chain).
- Changing analyzer rules, Record Book grading math, or paid odds API credit floors and schedules.

## Decision

Shrink `parlay.db` to only active state plus the archive snapshots replay and eval actually read, flatten and tighten
Litestream's compaction/restore configuration to kill the 24-hour L1 sawtooth, and block scanner wake-ups at Cloudflare.

### Before

```mermaid
flowchart LR
  BOT["Bots + Users"] -->|"54 cold starts / 4d"| CR["Cloud Run cold start<br/>(p50 15.4s, max 28.2s)"]
  CR -->|"downloads L9 + N x 125 MiB L1"| GCS[("GCS bucket<br/>2.49 GiB, 21 full copies")]
  APP["Live polls + syncs"] -->|"archives all ESPN + retains FINAL odds & retired players"| DB[("parlay.db<br/>142 MB")]
  DB -->|"125 MiB L1 per boot -> L2 -> L3"| GCS
```

### After

```mermaid
flowchart LR
  BOT["Scanners"] -->|"blocked at edge"| CF["Cloudflare WAF"]
  USER["Users"] --> CF --> CR["Cloud Run cold start<br/>(~2–4s steady)"]
  CR -->|"downloads small L9 + tiny deltas"| GCS[("GCS bucket<br/><200 MiB, flat levels")]
  APP["Syncs"] -->|"scoped archive + active players + pruned FINAL odds"| DB[("parlay.db<br/>~15–20 MB vacuumed")]
  DB -->|"small LTX syncs"| GCS
```

Pruning unread archive blobs, prior-week `FINAL` odds, and retired `nflverse` players beats paying for `min-instances=1`
(~$15–30/month vs. $0) and beats splitting `api_bodies` into a separate GCS-backed store (which adds a second
persistence path and complicates sandbox/eval replay). Flattening Litestream levels and tightening snapshot/retention
cadence beats dropping `-integrity-check quick` (76 ms) or using unsafe GCS lifecycle rules, because eliminating the
stacked 125 MiB L1/L2/L3 copies fixes both the 28s tail latency and the 2.49 GiB bucket bloat.

`complexity` is `medium` because the change coordinates archive write/retention rules, `FINAL`-game odds cleanup,
`nflverse` player filtering, a monotonic eval-snapshot watermark, a pruning migration, Litestream config/entrypoint
tuning, and Cloudflare runbook docs across several packages without breaking replay or sandbox fixtures. `risk` is
`high` because pruning production `api_responses`, `api_bodies`, and `odds`, running a live `VACUUM`, and changing
Litestream compaction settings touch persistent production state where an ordering mistake could lose replay data or
disrupt the replica, even though unit and migration tests cover the pruning logic.
