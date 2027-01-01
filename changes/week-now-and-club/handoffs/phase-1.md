# Phase 1 & 2 Handoff — `week-now-and-club`

## Done

- Restructured `web/templates/week.html` into Now (header, draft card, spotlight ticket cards / quiet-state card,
  Pick-Em summary) and a single compact Club strip (`data-club-strip`) with `Group record ({season})`,
  `W–L`/`Streak`/`Graded`, optional `data-recap-link`, one `Record Book →` link (`/record?season={season}`), and one
  `/groups` link (`{n} member(s) · invite & schedules`).
- Deleted Recent slips, Recurring schedules, and Members sections from `web/templates/week.html`.
- Trimmed `GroupOverviewPage`, `groupOverviewInput`, `buildGroupOverviewPage`, `loadGroupWeekOverviews`, and `groupWeek`
  in `internal/web/home.go`: dropped `RecentSlips`, `Schedules`, `Members`, `RecentSlipCard`, `recentSlipResult`,
  `recentResultClass`, `versusReasonTone`, `recentSlipsLimit`; added `MemberCount`.
- Exported `NewScheduleViews` from `internal/web`.
- Added `GroupSlipSchedules` to `internal/groups.InviteStore`.
- Loaded active group members and schedules in `internal/groups/handlers.go` (`renderGroups`) and rendered the new
  `group-schedules` partial from `web/templates/partials.html` inside the active group card in
  `web/templates/groups.html`.
- Updated tests (`internal/web/home_test.go`, `internal/web/home_overview_test.go`, `internal/web/record_test.go`,
  `internal/web/draft_slips_test.go`, `internal/web/template_components_test.go`, `internal/groups/handlers_test.go`).
- Updated `docs/concepts/groups.md`.
- Rebuilt `web/static/app.js` and `web/static/app.css`.

## Deviations

- Did not run `mise run phone-audit` (Playwright/browser audit) in this pass; the two remaining `phone-audit` checkbox
  items in `design.md` stay unticked for manual/CI browser audit verification.

## Open issues

- Run `mise run phone-audit` for `groups`, `week-shared`, `week-solo`, and `week-outsider` and update
  `scripts/phone-allow.json` if any selectors shift.

## Files touched

- `web/templates/week.html`
- `web/templates/groups.html`
- `web/templates/partials.html`
- `web/static/app.css`
- `web/static/app.js`
- `internal/web/home.go`
- `internal/groups/groups.go`
- `internal/groups/handlers.go`
- `internal/web/home_test.go`
- `internal/web/home_overview_test.go`
- `internal/web/record_test.go`
- `internal/web/draft_slips_test.go`
- `internal/web/template_components_test.go`
- `internal/groups/handlers_test.go`
- `docs/concepts/groups.md`
- `changes/PLAN.md`
- `changes/week-now-and-club/proposal.md`
- `changes/week-now-and-club/design.md`

## Next-phase notes

Next item in `changes/PLAN.md`: **6. `live-today-board`**.
