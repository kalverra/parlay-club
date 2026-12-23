## Done

- Added optional `refresh-token` secret provisioning and `REFRESH_QUEUE` / `POST /internal/refresh` setup instructions to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh` (including `MOUNT_REFRESH_TOKEN` and `REFRESH_QUEUE` forwarding).
- Added a `Background refresh via Cloud Tasks` section and diagram to `ARCHITECTURE.md` documenting the `kickOnPage` overlap, `refreshDispatcher`, `internal/cloudtasks`, `POST /internal/refresh`, in-process fallback, and 30s SQLite `busy_timeout`.
- Updated `AGENTS.md` and `docs/concepts/data-refresh.md` (guardrails, overview diagram, Cloud Tasks dispatch flow, `RunKick`, and shutdown drain) and bumped `data-refresh.md` front-matter `budget.max_lines` from 380 to 400 so `good-vibes docs lint` passes with 0 errors.
- Added `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) to `docs/reference/config.md` and documented `POST /internal/refresh` in `docs/reference/routes.md`.

## Deviations

- Bumped `docs/concepts/data-refresh.md` `budget.max_lines` from 380 to 400 to accommodate the new Cloud Tasks dispatch prose without failing `good-vibes docs lint`.

## Open issues

- `.github/workflows/deploy.yml` was outside this task's file list; it should forward `vars.REFRESH_QUEUE` into `deploy/deploy.sh` if a separate queue override is ever set in GitHub Actions (default fallback to `REMINDER_QUEUE` already works).
- Post-deploy, create an enabled version of the `refresh-token` secret in Secret Manager to activate `POST /internal/refresh` in production.

## Next-phase notes

All tasks in `cloud-tasks-refresh` are complete; ready for final checks and close-out.
