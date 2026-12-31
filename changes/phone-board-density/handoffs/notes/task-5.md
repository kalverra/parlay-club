## Done

- Conformed `week.html` to a compact wrapping title/action bar, `.ui-card-pad` summary cards, tighter spotlight ticket-stub layout, hairline `.ui-row-list` / `.ui-row-item` recent slips rows, wrapped primary names, and a `44px`-tall schedule select.
- Conformed `pickem.html` to a compact header, `.ui-chip--compact` week strip, tighter progress card and bar, hairline `.ui-row-list` game list with `min-h-11` choice buttons, and wrapped team/dialog names.
- Conformed `live.html` and `live-panel` to a compact single-row header (`Live`, status badge, compact `Alive only` chip), hairline versus standings and Upcoming lists, wrapped slip/matchup/selection names, and compact `Open slip`, research, and play-marker hit areas.
- Tightened `.ui-mode-banner` and `.ui-ticket-stub` phone padding in shared CSS while reopening the original spacing at `640px`; updated affected tests and regenerated `web/static/app.css`.
- Verified `go test -short ./internal/web` passes after the sweep.

## Deviations

- None. The live summary counts stay on their own compact line beneath the header so `data-live-summary-strip` / `data-live-summary-counts` remain intact and the header can hold `Live`, status, and `Alive only` on one row.

## Open issues

- `data-live-summary-strip` is now a plain counts line rather than a bordered strip; keep the hook when later live-header work lands.
- Week's secondary text links (`Custom / recurring`, `Invite friends`, `Full record book`) remain inline text links rather than buttons; the primary actions and controls are on the `44px` floor.
- Live play-marker buttons use an invisible `after:-inset-2.5` hit area; very close plays on one progress bar could have overlapping hit boxes.

## Next-phase notes

- Reuse `.ui-row-list` / `.ui-row-item`, `.ui-card-pad`, and the compact single-row header pattern from these three screens for the remaining slip and share sweeps.
- `.ui-mode-banner` and `.ui-ticket-stub` padding are now phone-compact globally, so slip and share screens inherit the tighter banners/stubs without template changes.
- When auditing touch targets, account for `.ui-chip--compact::after`, `.ui-segmented > *::after`, and the live play-marker `::after` hit extension rather than raw box height.

## Commit

feat(ui): compact week, pick-em, and live screens

Week, Pick-Em, and Live still spent phone space on oversized cards, stacked chips, and truncated names. They now share the compact headers, hairline row lists, compact chips, and wrapped identities used by the pick board.
