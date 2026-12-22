## Done

- Mounted authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` (registered in `internal/web/slips.go`, `internal/web/render.go`, and `internal/web/render_test.go`) backed by `record.Service.LoadWeeklyRecap`.
- Added phone-first `web/templates/recap.html` rendering week switcher, Co-Op/Versus/Pick-Em score strips, Weekly Superlatives cards, settled Co-Op slips with inline Sweat Autopsy, and Versus match rows without personal dollar wagers or admin controls.
- Added slim `"Week N Recap →"` entry links (`data-recap-link`) on `/groups/{id}/week` (`internal/web/home.go`, `web/templates/week.html`) and `/record` (`internal/web/record.go`, `web/templates/record.html`) whenever settled weeks exist.
- Added `internal/web/recap_test.go` covering empty state, invalid `?week=`, no active group, cross-mode rendering, superlatives, omission of personal wagers, week switching, 404 group isolation, entry link visibility, and zero metered refresh calls.
- Documented Weekly Club Recap in `GLOSSARY.md`, `docs/concepts/record-book.md` (trimmed to stay within the 250-line concept doc budget), and `docs/reference/routes.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 can wrap the recap body in `web/templates/recap.html` with `#recap-share-card` and add the **Share Recap** button using the generalized `[data-share-card-image]` handler in `web/static/app.js`.
- `recap.html` already omits all personal dollar wagers and admin controls, so wrapping it for share-card capture preserves privacy by construction.
