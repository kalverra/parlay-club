## Done

- Added `TabPickEm` (`Pick-Em`, `/pickem`) to `navTabs` in `internal/web/page.go`, registered `pickem` and `pickem-card-swap` in `internal/web/render.go`, and mounted `pickEmHandlers` in `internal/web/routes.go`.
- Implemented `internal/web/pickem.go` with `GET /pickem`, `PUT /pickem/picks`, and `DELETE /pickem/picks/{gameID}` reading cached `games` and `odds` only (zero calls to `Refresher`), enforcing group membership and `deps.now()` kickoff locks (`409 Conflict` via `pickem.CanEdit`), and returning single-card HTMX swaps plus an OOB `#pickem-progress` update (or `303 See Other` redirects for non-HTMX requests).
- Created phone-first `web/templates/pickem.html` with week switcher chips, progress bar, compact cached spread/total/moneyline display, weather badges via `gameWeatherSummary`, one-tap Away/Home selection/clear buttons, neutral pre-kickoff pick counts, and post-kickoff group pick reveals.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, and `internal/web/render_test.go` for the 5 bottom-bar tabs and `pickem.html` template, and added `internal/web/pickem_test.go` covering cached lines/weather, pre/post-kickoff privacy, HTMX and redirect mutations, kickoff lock (`409`), invalid team (`422`), group isolation (`403`), empty/no-group/404 states, and zero `Refresher` calls.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 4 can add the Pick-Em status card on `/groups/{id}/week` using `Store.UpcomingWeeks`, `Store.GamesForWeek`, and `Store.PickEmPicksForGroupWeek`, linking directly to `/pickem?week={id}`.
- `pickem.html` keeps the card and progress strip as named templates (`pickem-card`, `pickem-progress`, `pickem-card-swap`) so later tasks can add the Record Book link and "Build parlay slip" dialog in place.
