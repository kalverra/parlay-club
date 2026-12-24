## Done

- Replaced `trackDailyVisitor` with a stateless `trackPageViews` middleware mounted just inside `RequireUser`, logging `page view` with `user_id`, `person`, and `screen` for signed-in full-page 2xx responses, including groups pages.
- Added `web.PersonLabel` for first name plus last initial, one-word names, email/blank fallbacks, and non-Latin names.
- Added the single Go screen-name table plus `ScreenName` and `ScreenNameForPath` in `internal/web/engagement.go`.
- Added label, path-resolution, source-scanned screen coverage, page-view logging, groups-page, noise-filter, and two-server/two-device distinct-account tests.

## Deviations

- Updated `deploy/monitoring/metrics/dau.json` to filter `jsonPayload.message="page view"` as a temporary compatibility change. The old metric definition remains until task 2 retires it, and the monitoring test that requires every metric message to exist in code would otherwise fail after removing the old log line.

## Open issues

- The old `parlay_daily_active_users` and `parlay_full_page_visits` metrics, the visitor dashboard panel, and the digest still need task 2's retirement and replacement work.
- `dau.json` now points at page-view lines, so it counts page views rather than unique users until task 2 retires it.

## Next-phase notes

- Reuse `web.PersonLabel`, `web.ScreenName`, and `web.ScreenNameForPath` for `POST /engagement`; `ScreenNameForPath` uses a ServeMux built from the screen table, so literal routes win over `{id}` patterns.
- `newMux` now takes a `pageViews func(http.Handler) http.Handler` argument in tests and production; pass `trackPageViews(logger, auth.UserFrom)` to exercise page-view logging.
- Screen labels currently include `Groups`, `Group settings`, `This week`, `Pick board`, `Player research`, `Player lines`, `Record Book`, `Weekly Recap`, `Docs`, `Glossary`, `Grading & Rules`, `Market-Wide Eval`, and `Sandbox`.
- Add any new full-page signed-in GET route to the screen table; the source-scanning coverage test fails until it is named or listed as a non-screen route.

## Commit

feat(server): log signed-in page views

Replace the in-memory visitor map with stateless page view logs and a shared screen table so restarts and extra devices can be counted by distinct account, while every signed-in screen is covered by a drift test.
