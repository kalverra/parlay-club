## Done

- Mounted `POST /slips/{id}/delete` in `internal/web/slips.go` and implemented `deleteSlip` in `internal/web/manage.go` with server-side `DeleteSlip` verification, HTTP 422 re-rendering on `ErrDeleteConfirmMismatch`, and redirect to `/groups/{groupID}/week` (`HX-Redirect` for HTMX, `303 See Other` otherwise).
- Added the risk-tiered delete section to `web/templates/slip_manage.html` and progressive-enhancement name-matching unlock in `web/static/app.js` (1-step `confirm(...)` card for `TierLow` unused closed and throwaway open one-off slips; Danger zone with concrete blast-radius bullets and typed slip-name confirmation for `TierHigh` slips).
- Added handler and template tests in `internal/web/manage_test.go` covering `TierLow` and `TierHigh` rendering, non-member 404s, HTMX/standard redirects, stale-tier races, deleted `/slips/{id}` and `/s/{token}` 404s, and recurring-week skip persistence.
- Updated `docs/concepts/slips.md` (manage/delete rules, error table, budget) and `docs/reference/schema.md` (`0032_schedule_skips.sql`, version 32, `group_slip_schedule_skips`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
