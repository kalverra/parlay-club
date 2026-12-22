## Done

- Added `internal/web/modes.go` with slip mode badge helpers (`slipModePresentation`, `modeBadgeClass`), Versus preset options, and form parsing/validation for `slip_mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct`, plus `ErrVersusNeedsGroup`.
- Wired Co-Op/Versus creation and one-tap Versus rule presets into `/slips/new` (`internal/web/slips.go`, `web/templates/slip.html`, `web/static/app.js`) for both one-off slips and recurring schedules, hiding Versus controls for 1-person groups and rejecting solo Versus submissions with 422.
- Wired `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` into recurring schedule JSON and form handlers (`internal/web/schedules.go`), preserving existing mode and rules when a PATCH only updates `legs_per_member`.
- Added automatic `Single-Player`, `Co-Op`, and `Versus` mode badges (plus Versus rule summaries) across week cards (`internal/web/home.go`, `web/templates/week.html`), slip headers (`web/templates/partials.html`), and manage pages (`internal/web/manage.go`, `web/templates/slip_manage.html`), with streamlined Single-Player copy (`Solo · X/Y picks` on week cards; omitting `· 1 member` on locked slip headers).
- Added handler tests in `internal/web/slip_modes_test.go` covering solo visibility, one-off and recurring Versus creation, invalid bounds, schedule API preservation on PATCH, and badges across week/slip/manage views; updated two existing assertions in `internal/web/home_test.go` and `internal/web/next_test.go` for the streamlined Single-Player copy.

## Deviations

- On `/slips/new` (`POST /slips`), kept the existing `mode` form field for `one_off`/`recurring` and used `slip_mode` for `coop`/`versus` so existing `/slips/new?mode=recurring` links and tests stay intact. The schedule API (`/groups/{id}/schedules`) uses `mode` directly because schedules have no one-off/recurring toggle.
- In `web/templates/partials.html`, gated `· N members` on `gt .Slip.MemberCount 1` instead of `not .Slip.IsSinglePlayer` so multi-member test slips still display their member count while real 1-member slips stay streamlined.
- `slip_manage.html` shows the mode badge and Versus rule summary in its header; the create-slip form lives in `web/templates/slip.html`.

## Open issues

None.

## Next-phase notes

- Task 7 can reuse `slips.VersusRuleSummary`, `slips.PctInBounds`, and `SlipView.IsVersus` / `SlipView.RulesSummary` when scoping `internal/web/pick.go` and `internal/board/` to `VisibleLegsForViewer` and displaying `per_leg` / `ticket` Hit chance UX.
