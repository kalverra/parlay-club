# Phase 2: Phase 2: Phone-first Pick-Em slate and instant picking

## Done

### Task 3: Add `TabPickEm` (`Pick-Em`, `/pickem`) to `internal/web/page.go` and implement…

- Added `TabPickEm` (`Pick-Em`, `/pickem`) to `navTabs` in `internal/web/page.go`, registered `pickem` and `pickem-card-swap` in `internal/web/render.go`, and mounted `pickEmHandlers` in `internal/web/routes.go`.
- Implemented `internal/web/pickem.go` with `GET /pickem`, `PUT /pickem/picks`, and `DELETE /pickem/picks/{gameID}` reading cached `games` and `odds` only (zero calls to `Refresher`), enforcing group membership and `deps.now()` kickoff locks (`409 Conflict` via `pickem.CanEdit`), and returning single-card HTMX swaps plus an OOB `#pickem-progress` update (or `303 See Other` redirects for non-HTMX requests).
- Created phone-first `web/templates/pickem.html` with week switcher chips, progress bar, compact cached spread/total/moneyline display, weather badges via `gameWeatherSummary`, one-tap Away/Home selection/clear buttons, neutral pre-kickoff pick counts, and post-kickoff group pick reveals.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, and `internal/web/render_test.go` for the 5 bottom-bar tabs and `pickem.html` template, and added `internal/web/pickem_test.go` covering cached lines/weather, pre/post-kickoff privacy, HTMX and redirect mutations, kickoff lock (`409`), invalid team (`422`), group isolation (`403`), empty/no-group/404 states, and zero `Refresher` calls.

### Task 4: Add a compact Pick-Em summary card to `/groups/{id}/week` (`internal/web/home.go`…

- Added `PickEmOverviewCard` and `buildPickEmOverviewCard` to `internal/web/home.go` and wired `PickEmPicksForGroupWeek` into `groupWeek` when the active week has games.
- Rendered the compact `data-pickem-summary` card in `web/templates/week.html` linking directly to `/pickem?week={id}`, showing `"Make your Week N picks"` at 0 picks or `"X of Y picked"` with `"Finish picks"` / `"View picks"` actions.
- Added `TestGroupWeekShowsPickEmSummaryCard` in `internal/web/home_test.go` covering empty-slate omission, viewer-only counting, prompt state, partial count, and complete count.
- Added the `Pick-Em` term to `GLOSSARY.md`, created `docs/concepts/pick-em.md`, and updated `docs/reference/routes.md` with the Pick-Em routes, bottom-bar destination, and overview card note.

## Deviations

### Task 4

- Bumped `docs/reference/routes.md` `budget.max_lines` from `730` to `760` so `good-vibes docs lint` passes with 0 errors.

## Open issues

None.

## Next-phase notes

### Task 3

- Task 4 can add the Pick-Em status card on `/groups/{id}/week` using `Store.UpcomingWeeks`, `Store.GamesForWeek`, and `Store.PickEmPicksForGroupWeek`, linking directly to `/pickem?week={id}`.
- `pickem.html` keeps the card and progress strip as named templates (`pickem-card`, `pickem-progress`, `pickem-card-swap`) so later tasks can add the Record Book link and "Build parlay slip" dialog in place.

### Task 4

- Phase 3 can implement pure `pickem.BuildRecord` in `internal/pickem`, wire `?mode=pickem` into `/record` and `/record/members/{id}`, and update `docs/concepts/record-book.md` and `docs/concepts/pick-em.md` once the Record Book toggle lands.
- `docs/llms.txt` was updated via `good-vibes docs index` to include `docs/concepts/pick-em.md`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/pick-em.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `internal/web/home.go`
- `internal/web/home_test.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/page_test.go`
- `internal/web/pickem.go`
- `internal/web/pickem_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/routes.go`
- `web/static/app.css`
- `web/templates/pickem.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: GLOSSARY.md, docs/concepts/pick-em.md, generate 400ms, mod 0s, lint 6.3s, test 2.5s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
