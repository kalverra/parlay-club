## Done

- Split the `GRADED` and `OPEN` branches of `slip-panel` in `web/templates/partials.html` so `GRADED` stays unchanged while `OPEN` renders a single unified `.ui-slip-card` ticket (compact header with scope badge, Share, `⋯` overflow menu for `+ New slip` and `Manage slip`, one subtitle line with combined odds + hit chance + pick count, and `slip-review-tags`; no `OPEN` pill or `Log wager` button).
- Replaced the standalone `.ui-next-card` on `OPEN` slips with a slim inline `data-next-strip` (title, deadline, detail for `closed`/`join` states, primary CTA, and nudge buttons).
- Hid `PENDING` result pills and grading menus on ungraded `OPEN` legs (matching `LOCKED`), kept conditional live progress hero and per-leg live progress blocks for open slips with started games, moved `slip-compounding-card` into the ticket card footer with `border-t border-line`, and moved slump nudges and `#slip-highlights` below the ticket card.
- Removed `border-b border-line` from `slip-compounding-card` and wrapped each caller (`LOCKED`, `OPEN`, and `pick-tray`) with the appropriate edge hairline (`border-t` or `border-b`) to avoid double borders.
- Updated `internal/web/slips_test.go` (`TestSlipPageShowsTheSlip`, `TestLegResultMenuGradesALeg`, and added `TestOpenSlipUnifiedTicketCard`) and `docs/concepts/slips.md`; regenerated `web/static/app.css`.

## Deviations

- Preserved conditional `.Slip.Live.Show` (`slip-live-hero-body`) and per-leg `.Live` (`leg-live-progress-block`) blocks inside the unified `OPEN` ticket card because `TestSlipHubLiveProgressStates/live`, `TestSlipPanelSSERefreshesLiveProgress`, and `TestHelpBubblesTargetExistingDocsAnchors` exercise live updates on an `OPEN` slip whose game has started. Normal pre-kickoff `OPEN` slips omit both.

## Open issues

None.

## Next-phase notes

- All tasks in the design are complete. Visually inspect a 390px phone viewport in sandbox mode if not already done during verification.
