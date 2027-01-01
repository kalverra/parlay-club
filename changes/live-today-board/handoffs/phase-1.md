# Handoff: `live-today-board`

## Done

- Added `LiveBoardCard`, `LiveBoardLeg`, `LiveBoardQuiet`, `buildLiveBoard`, and `buildLiveBoardQuiet` in
  `internal/web/live.go`.
- Added `live-board` partial and registered it in `internal/web/render.go`.
- Replaced collapsible per-slip `<details>` cards in `live-panel` (`web/templates/partials.html`) with a compact
  `<nav data-live-slips>` link strip above the merged per-game board.
- Added quiet-state line (`data-live-board-quiet`) above scheduled cards when no board card is `LIVE`.
- Updated `web/client/features/live-panel.ts` and `web/client/features/live-panel.test.ts` to match
  `[data-live-slip-card]` and drop the expand/collapse override map; rebuilt `web/static/app.js`.
- Updated `internal/web/live_test.go` (including new `TestLiveBoardMergesGamesSortsFinalAndShowsPushedLeg`),
  `internal/web/live_chance_parity_test.go`, and `internal/web/slip_price_chance_test.go`.
- Updated `ARCHITECTURE.md`, `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and
  `docs/reference/routes.md`.

## Deviations

- `internal/web/slip_price_chance_test.go` asserted `data-live-versus-board` on `/live`; updated to assert the viewer's
  board card renders and Versus standings remain on the slip page, and removed the unused `versusMemberRow` helper.
- `internal/web/live_chance_parity_test.go` matched `data-live-key="parlay-prob:\d+"` on `/live`; updated to match
  `Live (\d+%)` from the slip strip's status pill.

## Open issues

- None yet; pending `phone-audit` completion.

## Files touched

- `internal/web/live.go`
- `internal/web/render.go`
- `internal/web/live_test.go`
- `internal/web/live_chance_parity_test.go`
- `internal/web/slip_price_chance_test.go`
- `web/templates/partials.html`
- `web/client/features/live-panel.ts`
- `web/client/features/live-panel.test.ts`
- `web/static/app.js`
- `ARCHITECTURE.md`, `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`,
  `docs/reference/routes.md`
- `changes/PLAN.md`, `changes/live-today-board/proposal.md`, `changes/live-today-board/design.md`

## Next-phase notes

- After `phone-audit` passes (and any `scripts/phone-allow.json` selector shifts are updated), tick the final checkbox
  in `design.md`, commit, and push.
