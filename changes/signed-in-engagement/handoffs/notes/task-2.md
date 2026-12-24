## Done

- Added `parlay_user_activity` and `parlay_page_views` log-based metrics with account, person, and screen labels, plus definition tests.
- Replaced the visitor dashboard panel with **Unique Users (last 24 hours, 7 days, 30 days)**, counting distinct `user_id` values with `sum_over_time`, and retired `parlay_daily_active_users` and `parlay_full_page_visits` in `retired.json`.
- Extended `scripts/weekly-stats.py` to read `page view` logs and print exact distinct-account counts per Eastern calendar day, ISO week, and month, with midnight, DST fall-back, duplicate-view, rename, and malformed-entry tests.
- Updated `docs/runbooks/deploy.md` with the unique-users panel, retired metrics, digest output, and raw-log comparison command.

## Deviations

- The design did not name the week boundary; the digest groups weeks as ISO weeks (Monday-Sunday) and says so in its output.

## Open issues

- `parlay_user_activity` currently filters only `page view` lines because `screen time` lines are not emitted until Phase 2; extend its filter then so the metric covers both sources.
- `docs/runbooks/deploy.md` is at its 300-line budget; further additions need trimming or a budget override with a reason.
- After deploy, run `apply.sh` and compare the dashboard's last-24-hour unique users with distinct `user_id` values in raw `page view` logs using the runbook command.

## Next-phase notes

- `parlay_page_views` is defined and ready for the Phase 3 "Who uses what?" page-views-by-screen panel.
- `scripts/weekly-stats.py` has `analyze_signed_in_users`, `ENGAGEMENT_PAGE_VIEW_MESSAGE`, and a separate engagement log query budget; reuse or extend them for screen-time reporting.
- Change the `parlay_user_activity` filter in `deploy/monitoring/metrics/user-activity.json` to include `screen time` when that log line lands.

## Commit

feat(engagement): count unique signed-in users

The old daily-active and full-page-visit metrics inflated one person across restarts and ignored Eastern calendar boundaries. Distinct account counts from the stateless page-view logs make the dashboard and weekly digest report true signed-in usage.
