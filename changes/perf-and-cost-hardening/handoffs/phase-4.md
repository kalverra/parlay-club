# Phase 4: Phase 4: Tune Litestream and switch deployment defaults to `us-east1`

## Done

### Task 8: Update `deploy/litestream.yml` (`sync-interval: 30s`, L1 compaction `15m`) and…

- Set `sync-interval: 30s` and L1 compaction interval to `15m` in `deploy/litestream.yml`.
- Changed `litestream restore` in `deploy/entrypoint.sh` from `-integrity-check full` to `-integrity-check quick`.
- Updated `docs/concepts/persistence.md` to match the new sync interval, L1 compaction level, and quick integrity check.

### Task 9: Switch default `REGION` to `us-east1` in `deploy/setup.sh`, update…

- Switched the default `REGION` from `us-east4` to `us-east1` in `deploy/setup.sh` (usage help and variable default).
- Updated `docs/guides/gcp-setup.md` and `docs/runbooks/deploy.md` to reference `us-east1` instead of `us-east4`.
- Verified `good-vibes verify actionlint` passes on `.github/` and `docs/guides/gcp-setup.md` / `docs/runbooks/deploy.md` have no `good-vibes docs lint` issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `deploy/entrypoint.sh`
- `deploy/litestream.yml`
- `deploy/setup.sh`
- `docs/concepts/persistence.md`
- `docs/guides/gcp-setup.md`
- `docs/runbooks/deploy.md`

## Run log

- Mode: 
- Checkpoints: task-8, task-9
- Verify: verify passed: gv-fix 100ms, test 700ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
