## Done

- Added `PickEmOverviewCard` and `buildPickEmOverviewCard` to `internal/web/home.go` and wired `PickEmPicksForGroupWeek` into `groupWeek` when the active week has games.
- Rendered the compact `data-pickem-summary` card in `web/templates/week.html` linking directly to `/pickem?week={id}`, showing `"Make your Week N picks"` at 0 picks or `"X of Y picked"` with `"Finish picks"` / `"View picks"` actions.
- Added `TestGroupWeekShowsPickEmSummaryCard` in `internal/web/home_test.go` covering empty-slate omission, viewer-only counting, prompt state, partial count, and complete count.
- Added the `Pick-Em` term to `GLOSSARY.md`, created `docs/concepts/pick-em.md`, and updated `docs/reference/routes.md` with the Pick-Em routes, bottom-bar destination, and overview card note.

## Deviations

- Bumped `docs/reference/routes.md` `budget.max_lines` from `730` to `760` so `good-vibes docs lint` passes with 0 errors.

## Open issues

None.

## Next-phase notes

- Phase 3 can implement pure `pickem.BuildRecord` in `internal/pickem`, wire `?mode=pickem` into `/record` and `/record/members/{id}`, and update `docs/concepts/record-book.md` and `docs/concepts/pick-em.md` once the Record Book toggle lands.
- `docs/llms.txt` was updated via `good-vibes docs index` to include `docs/concepts/pick-em.md`.
