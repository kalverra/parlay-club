## Done

- Added the `from=signals` case to `addLeg` in `internal/web/slips.go`, backed by `renderSignalsAddedLeg` in `internal/web/signals.go`. A normal add reloads the viewer's week, finds the row whose `Picked` matches the new leg ID, rebuilds its typed reason, and returns that single row marked `Added` with `Hx-Trigger: tray-updated, slip-updated`.
- Full-slip and no-matching-row adds return the whole `#signals-body` with `Hx-Retarget: #signals-body`; refused adds keep the existing 422 responses and add nothing.
- Added `board.SignalReasonFor` so the add response uses the same reason builder as `BuildSignalList`, and registered `signal-row` in `partialFiles`.
- Changed the row add form to target `closest li` so a normal add swaps one row and full-slip replies retarget the body; `#signals-body` now refetches `GET /slips/{id}/pick/signals/list` with `#signals-state` on `board-updated from:body`.
- Added tests for the row swap and triggers, last-slot retarget, no-match body response, 422 refusals (full slip, kicked-off game, Versus range), a Draft slip, and the refetch markup.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phone audit selectors still apply: rows use `[data-signal-row]`, the Good Price tab is `?sig=good_price` with `data-signal-tab="good_price"`, and rows now carry `data-signal-added` after an add.
- The `#signals-body` refetch uses the list route with hidden state fields, matching the pick slate pattern; it keeps the current filters after a tray removal fires `board-updated`.

## Commit

feat(signals): add legs in place from the list

Adding a leg from Signals swaps only that row and marks it Added so nothing moves under a second tap. Full-slip and unmatched adds redraw the body, and board updates keep the screen in step with tray removals.
