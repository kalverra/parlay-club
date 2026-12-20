## Commit

fix(eval): split snapshot timeouts and add backoff

Eval snapshot refreshes previously shared a 45-second deadline between replay and persistence and retried on every full-page GET after failure, which could saturate Cloud Run. Splitting replay and save timeouts, adding a 5-minute failure cooldown under `eval:snapshot`, and adding HTTP 429 and repeated failure alerts keeps background refreshes bounded.

## Review fix

- Updated `## Monitoring and alerts` in `docs/runbooks/deploy.md` to match `deploy/monitoring/apply.sh`: 14-panel dashboard, log-based metrics including `parlay_eval_snapshot_failures`, and all seven alert policies including `Parlay Club — HTTP 429s` and `Parlay Club — Eval Snapshot Failures`.
- Verified with `good-vibes docs lint` (0 errors, no warnings on `docs/runbooks/deploy.md`).
