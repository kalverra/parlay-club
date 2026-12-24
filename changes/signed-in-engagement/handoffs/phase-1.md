# Phase 1: Phase 1: Count people correctly

## Done

### Task 1: Replace `trackDailyVisitor` with the stateless signed-in page view log, the `person`…

- Replaced `trackDailyVisitor` with a stateless `trackPageViews` middleware mounted just inside `RequireUser`, logging `page view` with `user_id`, `person`, and `screen` for signed-in full-page 2xx responses, including groups pages.
- Added `web.PersonLabel` for first name plus last initial, one-word names, email/blank fallbacks, and non-Latin names.
- Added the single Go screen-name table plus `ScreenName` and `ScreenNameForPath` in `internal/web/engagement.go`.
- Added label, path-resolution, source-scanned screen coverage, page-view logging, groups-page, noise-filter, and two-server/two-device distinct-account tests.

### Task 2: Add the activity and page view metrics, swap the visitor panel for unique users, retire…

- Added `parlay_user_activity` and `parlay_page_views` log-based metrics with account, person, and screen labels, plus definition tests.
- Replaced the visitor dashboard panel with **Unique Users (last 24 hours, 7 days, 30 days)**, counting distinct `user_id` values with `sum_over_time`, and retired `parlay_daily_active_users` and `parlay_full_page_visits` in `retired.json`.
- Extended `scripts/weekly-stats.py` to read `page view` logs and print exact distinct-account counts per Eastern calendar day, ISO week, and month, with midnight, DST fall-back, duplicate-view, rename, and malformed-entry tests.
- Updated `docs/runbooks/deploy.md` with the unique-users panel, retired metrics, digest output, and raw-log comparison command.

## Deviations

### Task 1

- Updated `deploy/monitoring/metrics/dau.json` to filter `jsonPayload.message="page view"` as a temporary compatibility change. The old metric definition remains until task 2 retires it, and the monitoring test that requires every metric message to exist in code would otherwise fail after removing the old log line.

### Task 2

- The design did not name the week boundary; the digest groups weeks as ISO weeks (Monday-Sunday) and says so in its output.

## Open issues

### Task 1

- The old `parlay_daily_active_users` and `parlay_full_page_visits` metrics, the visitor dashboard panel, and the digest still need task 2's retirement and replacement work.
- `dau.json` now points at page-view lines, so it counts page views rather than unique users until task 2 retires it.

### Task 2

- `parlay_user_activity` currently filters only `page view` lines because `screen time` lines are not emitted until Phase 2; extend its filter then so the metric covers both sources.
- `docs/runbooks/deploy.md` is at its 300-line budget; further additions need trimming or a budget override with a reason.
- After deploy, run `apply.sh` and compare the dashboard's last-24-hour unique users with distinct `user_id` values in raw `page view` logs using the runbook command.

## Next-phase notes

### Task 1

- Reuse `web.PersonLabel`, `web.ScreenName`, and `web.ScreenNameForPath` for `POST /engagement`; `ScreenNameForPath` uses a ServeMux built from the screen table, so literal routes win over `{id}` patterns.
- `newMux` now takes a `pageViews func(http.Handler) http.Handler` argument in tests and production; pass `trackPageViews(logger, auth.UserFrom)` to exercise page-view logging.
- Screen labels currently include `Groups`, `Group settings`, `This week`, `Pick board`, `Player research`, `Player lines`, `Record Book`, `Weekly Recap`, `Docs`, `Glossary`, `Grading & Rules`, `Market-Wide Eval`, and `Sandbox`.
- Add any new full-page signed-in GET route to the screen table; the source-scanning coverage test fails until it is named or listed as a non-screen route.

### Task 2

- `parlay_page_views` is defined and ready for the Phase 3 "Who uses what?" page-views-by-screen panel.
- `scripts/weekly-stats.py` has `analyze_signed_in_users`, `ENGAGEMENT_PAGE_VIEW_MESSAGE`, and a separate engagement log query budget; reuse or extend them for screen-time reporting.
- Change the `parlay_user_activity` filter in `deploy/monitoring/metrics/user-activity.json` to include `screen time` when that log line lands.

## Files touched

- `cmd/server/engagement.go`
- `cmd/server/engagement_test.go`
- `cmd/server/holiday_test.go`
- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/push_test.go`
- `cmd/server/refresh_test.go`
- `cmd/server/reminders_test.go`
- `cmd/server/sandbox_test.go`
- `deploy/monitoring/dashboard.json`
- `deploy/monitoring/metrics/dau.json`
- `deploy/monitoring/metrics/full-page-visits.json`
- `deploy/monitoring/metrics/page-views.json`
- `deploy/monitoring/metrics/user-activity.json`
- `deploy/monitoring/monitoring_test.go`
- `deploy/monitoring/retired.json`
- `docs/runbooks/deploy.md`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `scripts/weekly-stats.py`
- `scripts/weekly_stats_test.py`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 100ms, mod 0s, lint reused, changed: deploy/monitoring/monitoring_test.go, test reused, betterleaks 0s, weekly-stats-test reused; skipped: generate (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files)
- Rounds used: 1 of 3; verify failures: 1
