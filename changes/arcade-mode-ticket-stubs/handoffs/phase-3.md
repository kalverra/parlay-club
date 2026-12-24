# Phase 3: Phase 3: Active slips, Live match banners, and Match-Log history

## Done

### Task 5: Upgrade active/spotlight slip cards in `web/templates/week.html`, slip headers in…

- Added `ModePresentation` values to spotlight slips, slip views, manage views, and live/upcoming cards, and rendered arcade `mode-emblem` badges instead of muted mode pills in those surfaces.
- Turned week spotlight cards into perforated `.ui-ticket-stub` cards with colored `.ui-mode-rail` borders and a right-hand Next step stub, while slip headers and share headers now carry mode rails and emblems.
- Upgraded Live cards and Upcoming cards with full-width `.ui-mode-banner` headers color-coded by mode, keeping pre-reveal Versus privacy intact.
- Replaced the manage page's mode pill with a `.ui-mode-banner` header and added coverage in `internal/web/live_test.go` and `internal/web/slip_modes_test.go`.
- Regenerated `web/static/app.css`.

### Task 6: Upgrade Recent Slips in `web/templates/week.html` and graded slip histories in…

- Added a shared `mode-log-emblem` partial and switched Recent Slips on `week.html`, Graded slips on `record.html`, and Graded Versus slips on `record.html` to divided Match Log cards with fixed-width `1P` / `CO` / `VS` log emblems and outcome stamps.
- Added `Mode` and `UnitsPL` to graded slip views plus Versus outcome stamp fields (`HOUSE`, `PUSH`, `1ST / N`), deriving Co-Op `1P` vs `CO` modes from active group membership and slip membership.
- Recent Slips now carry `ModePresentation` and use actual slip member counts so single-member slips in multi-person groups show `1P`.
- Updated `docs/concepts/slips.md` for the arcade mode visual system and Match Log presentation, and synced `docs/concepts/record-book.md` to the new graded lists.
- Added `TestRecordAndWeekMatchLogEmblemsAndOutcomeStamps` covering the week Recent Slips log, Record Book Graded slips log, and Graded Versus slips log.
- Extracted recent-slip member count loading into `recentSlipMemberCounts` so `groupWeek` stays under the gocyclo limit.

## Deviations

### Task 5

- `.ui-ticket-stub`'s base `border` rule appeared later in `input.css` and was overriding `.ui-mode-rail`'s 5px left border. Added `.ui-ticket-stub.ui-mode-rail { border-left-width: 5px; }` so rail + ticket-stub framing renders as designed.

### Task 6

- None.

## Open issues

### Task 5

- `web/templates/week.html` still renders legacy mode pills for Recent Slips and Recurring schedules; Recent Slips is part of Task 6.
- `RecentSlipCard` and `ScheduleView` still carry the old `ModeBadge` / `ModeClass` fields; Task 6 can add `ModePresentation` to the history views and remove the legacy fields once no template uses them.
- Spotlight night stub uses a fixed `w-24` width so long Next step labels wrap within the perforated panel at phone width.

### Task 6

- `ScheduleView` still uses legacy `ModeBadge` / `ModeClass` fields on recurring schedules in `week.html`; Task 6 only upgraded Recent Slips and Record Book histories.
- `recordSlipModes` adds one `SlipMembers` query per graded Co-Op slip on `/record` to derive accurate `1P` vs `CO` modes.
- `docs/concepts/record-book.md` was also updated beyond the named `slips.md` so the concept doc matches the new Match Log markup.

## Next-phase notes

### Task 5

- `RecentSlipCard` still lacks a `Mode` field; add `modePresentation(displayMode)` there for the Match Log emblem column.
- Task 6 should add the log emblem variant using `ModePresentation.LogCode` and `.ui-mode-emblem--log`.
- `.ui-ticket-stub` notches rely on `var(--page)`; keep stub cards directly on the page canvas, not nested in another surface card.

### Task 6

- `mode-log-emblem` uses `ModePresentation.LogCode`; Task 5's `mode-emblem` partial remains for full-code banners and rails.
- Record Book graded Versus rows keep the podium pills and `Winner: ...` line while adding the right-aligned outcome stamp.
- `good-vibes docs lint` has zero errors after the doc updates (existing unrelated warnings remain).

## Files touched

- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `internal/web/home.go`
- `internal/web/live.go`
- `internal/web/live_test.go`
- `internal/web/manage.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `internal/web/record_unit_test.go`
- `internal/web/slip_modes_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`
- `web/templates/record.html`
- `web/templates/slip_manage.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix reused, changed: docs/concepts/record-book.md, docs/concepts/slips.md, generate 400ms, mod 0s, lint reused, test 2.8s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
