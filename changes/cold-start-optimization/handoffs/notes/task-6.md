# Task 6

## Done

- `docs/concepts/archive.md` now describes the scoped archive: odds, `espn:summary:*`, and `espn:roster:*` are stored,
  while `espn:scoreboard`, `espn:gamelog:*`, and `weather:*` only log timing. It replaces the append-only claim with the
  summary replace-latest rule and its `MAX(id)` watermark, and folds migration 0033 into the growth section.
- `docs/concepts/persistence.md` documents `levels: [15m, 1h]`, `snapshot 2h/12h`, the Litestream 0.5.20 pin, the
  cold-start full-database L0, and the 15–20 MB target after migration 0033. The boot and local-container commands stay
  as readable prose because concept docs allow only mermaid fences.
- `docs/runbooks/custom-domain.md` adds a free-plan WAF Custom Rule that blocks `/wp-*`, `/xmlrpc.php`, `/.env`,
  `/.git`, `service-account.json`, and `.php` paths at the edge, plus rollback and verification steps. Removed the
  retired `sources` and `last_verified` front-matter fields that tripped the docs linter.
- `docs/runbooks/deploy.md` adds the one-time migration 0033 checklist: drain to zero, restore and `VACUUM` a scratch
  copy, reseed a dated replica prefix, repoint `LITESTREAM_REPLICA_URL`, and delete the old prefix after a clean day.
- `good-vibes docs lint` reports 0 errors for the four changed docs.

## Deviations

- `docs/runbooks/deploy.md` line budget moved from 220 to 250 with an updated reason. The cutover checklist needs exact
  restore, `sqlite3`, and `LITESTREAM_REPLICA_URL` commands, and the file is still under the new cap at 239 lines.
- `docs/concepts/persistence.md` needed a structural cleanup to pass the changed-doc lint: it gained an `## Overview`
  mermaid diagram, its `sh` fences became prose, and two local database paths became plain words. Behavior is unchanged.
- The task's four-file list left other stale docs untouched: `docs/reference/schema.md`, `docs/reference/data-sources.md`,
  `docs/runbooks/archive-size.md`, and `docs/concepts/data-refresh.md` still carry pre-0033 wording. They are listed as
  open issues rather than edited outside the task.

## Open issues

- `docs/reference/schema.md` still ends at 0032: its summary, migration list, "fresh database ends at version 32", and
  "Add `0033_name.sql`" need updating. Its `api_responses` paragraph also still says rows are never updated or deleted,
  which is false for summaries now. It is at its 600-line budget, so it needs a trim or an override with a reason
  (precedent: `docs/reference/routes.md`).
- `docs/reference/data-sources.md` still says every successful call is saved raw. The archive now skips scoreboard,
  game-log, and weather bodies.
- `docs/runbooks/archive-size.md` has a post-deploy `VACUUM` section for migration 0022 only. It should point at the
  0033 cutover checklist, since 0033 leaves the same freed pages.
- `docs/concepts/data-refresh.md` does not mention the active-player `last_season` filter or the settled prior-week odds
  and injury prune.
- Roster snapshots still append on every fetch after 0033, so `parlay.db` will resume growing slowly with roster polls.
- The design's size numbers are unmeasured here: `parlay.db` under 20 MB, the GCS bucket under 200 MiB, and 2–4 s cold
  starts all need the production cutover and a bucket check.

## Next-phase notes

- The cutover needs a person with GCS and Litestream access. The deploy workflow cannot run `VACUUM` in the container,
  so the runbook's restored-copy reseed is the path.
- If `schema.md` is updated in a follow-up, add 0033 to the migration list and summary, change the fresh-database version
  to 33, and name 0034 as the next migration.
- Keep 0033 frozen. Later archive or settled-game pruning belongs in a new migration, and summary retention must stay on
  `MAX(id)` so `EvalWatermark` never points at a deleted row.

## Commit

docs: document archive compaction and cold starts

Replay and eval now read a scoped archive, Litestream keeps a short replica chain, and migration 0033 needs one vacuum
and replica cutover. The docs still described an append-only archive, 24-hour compaction tiers, and no post-deploy
compaction, so this updates them and adds the Cloudflare scanner rule.
