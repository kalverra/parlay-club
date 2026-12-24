## Done

- Added `ModePresentation` values to spotlight slips, slip views, manage views, and live/upcoming cards, and rendered arcade `mode-emblem` badges instead of muted mode pills in those surfaces.
- Turned week spotlight cards into perforated `.ui-ticket-stub` cards with colored `.ui-mode-rail` borders and a right-hand Next step stub, while slip headers and share headers now carry mode rails and emblems.
- Upgraded Live cards and Upcoming cards with full-width `.ui-mode-banner` headers color-coded by mode, keeping pre-reveal Versus privacy intact.
- Replaced the manage page's mode pill with a `.ui-mode-banner` header and added coverage in `internal/web/live_test.go` and `internal/web/slip_modes_test.go`.
- Regenerated `web/static/app.css`.

## Deviations

- `.ui-ticket-stub`'s base `border` rule appeared later in `input.css` and was overriding `.ui-mode-rail`'s 5px left border. Added `.ui-ticket-stub.ui-mode-rail { border-left-width: 5px; }` so rail + ticket-stub framing renders as designed.

## Open issues

- `web/templates/week.html` still renders legacy mode pills for Recent Slips and Recurring schedules; Recent Slips is part of Task 6.
- `RecentSlipCard` and `ScheduleView` still carry the old `ModeBadge` / `ModeClass` fields; Task 6 can add `ModePresentation` to the history views and remove the legacy fields once no template uses them.
- Spotlight night stub uses a fixed `w-24` width so long Next step labels wrap within the perforated panel at phone width.

## Next-phase notes

- `RecentSlipCard` still lacks a `Mode` field; add `modePresentation(displayMode)` there for the Match Log emblem column.
- Task 6 should add the log emblem variant using `ModePresentation.LogCode` and `.ui-mode-emblem--log`.
- `.ui-ticket-stub` notches rely on `var(--page)`; keep stub cards directly on the page canvas, not nested in another surface card.

## Commit

feat(web): add arcade framing to slips and live

Active slips, slip headers, and Live cards should carry the same color-coded arcade mode identity as Home and Create Slip. Using mode rails, match banners, emblems, and ticket-stub framing makes each mode recognizable at a glance while keeping mode rules and privacy boundaries unchanged.
