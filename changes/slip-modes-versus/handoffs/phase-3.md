# Phase 3: Phase 3: Slip creation, schedules, mode styling, and Versus pick board

## Done

### Task 6: Wire `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` (with one-tap rule…

- Added `internal/web/modes.go` with slip mode badge helpers (`slipModePresentation`, `modeBadgeClass`), Versus preset options, and form parsing/validation for `slip_mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct`, plus `ErrVersusNeedsGroup`.
- Wired Co-Op/Versus creation and one-tap Versus rule presets into `/slips/new` (`internal/web/slips.go`, `web/templates/slip.html`, `web/static/app.js`) for both one-off slips and recurring schedules, hiding Versus controls for 1-person groups and rejecting solo Versus submissions with 422.
- Wired `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` into recurring schedule JSON and form handlers (`internal/web/schedules.go`), preserving existing mode and rules when a PATCH only updates `legs_per_member`.
- Added automatic `Single-Player`, `Co-Op`, and `Versus` mode badges (plus Versus rule summaries) across week cards (`internal/web/home.go`, `web/templates/week.html`), slip headers (`web/templates/partials.html`), and manage pages (`internal/web/manage.go`, `web/templates/slip_manage.html`), with streamlined Single-Player copy (`Solo · X/Y picks` on week cards; omitting `· 1 member` on locked slip headers).
- Added handler tests in `internal/web/slip_modes_test.go` covering solo visibility, one-off and recurring Versus creation, invalid bounds, schedule API preservation on PATCH, and badges across week/slip/manage views; updated two existing assertions in `internal/web/home_test.go` and `internal/web/next_test.go` for the streamlined Single-Player copy.

### Task 7: Scope `internal/web/pick.go` and `internal/board/` highlights/signals/tray/dock…

- Added `MinHitPct` and `MaxHitPct` bounds filtering to `board.SuggestionOptions`, `board.HighlightOptions`, and `board.OptimizeOptions`, plus exported `board.RowHitPct` (preferring fair probability, falling back to implied odds, rejecting unpriced `OTHER` rows).
- Scoped `internal/web/pick.go` (`pickPageData`, `pickDetailData`, `dockFrom`, `pickPairRow`) and `internal/web/slips.go` (`highlights`, `slipHighlights`) strictly to `slips.VisibleLegsForViewer` so pre-reveal Versus picks never leak through combo warnings, Best Fits, Cleanest Builds, tray, or dock analyzer reviews.
- Added the Versus rules bar on `web/templates/pick.html`, `Outside rules` muted disabled buttons for out-of-range `per_leg` options, and the `?eligible=1` `"Hide ineligible"` toggle chip in `pick-detail`.
- Added `VersusTicketChanceView` to `PickDockView` and rendered live ticket Hit chance target indicators in both `pick-dock` and `pick-tray` for `ticket` rules, plus `"Ready up · Back to slip"` dock action copy for `slips.StepReady`.
- Added unit and handler privacy tests in `internal/board/versus_test.go` and `internal/web/pick_versus_test.go`.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 6

- On `/slips/new` (`POST /slips`), kept the existing `mode` form field for `one_off`/`recurring` and used `slip_mode` for `coop`/`versus` so existing `/slips/new?mode=recurring` links and tests stay intact. The schedule API (`/groups/{id}/schedules`) uses `mode` directly because schedules have no one-off/recurring toggle.
- In `web/templates/partials.html`, gated `· N members` on `gt .Slip.MemberCount 1` instead of `not .Slip.IsSinglePlayer` so multi-member test slips still display their member count while real 1-member slips stay streamlined.
- `slip_manage.html` shows the mode badge and Versus rule summary in its header; the create-slip form lives in `web/templates/slip.html`.

### Task 7

- Defaulted the `"Hide ineligible"` filter (`?eligible=1`) to off on server render so zero-JS visitors and tests see muted `Outside rules` options with an explicit toggle chip to hide them.

## Open issues

None.

## Next-phase notes

### Task 6

- Task 7 can reuse `slips.VersusRuleSummary`, `slips.PctInBounds`, and `SlipView.IsVersus` / `SlipView.RulesSummary` when scoping `internal/web/pick.go` and `internal/board/` to `VisibleLegsForViewer` and displaying `per_leg` / `ticket` Hit chance UX.

### Task 7

- Phase 4 can reuse `slips.VisibleLegsForViewer` and `slips.VersusRuleSummary` for the Versus lobby, activity feed filtering, and pre-reveal `/s/{token}` redaction.

## Files touched

- `internal/board/highlights.go`
- `internal/board/optimizer.go`
- `internal/board/suggestions.go`
- `internal/board/versus_test.go`
- `internal/web/home.go`
- `internal/web/home_test.go`
- `internal/web/manage.go`
- `internal/web/modes.go`
- `internal/web/next_test.go`
- `internal/web/pick.go`
- `internal/web/pick_versus_test.go`
- `internal/web/schedules.go`
- `internal/web/slip_modes_test.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/slip.html`
- `web/templates/slip_manage.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, test 3.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
