# Task 5 handoff

## Done

- Taught `applyPreviewStake` to update every `[data-payout]` container in the document, reading each container's `data-decimal-odds` and writing `[data-payout-label]` and `[data-payout-profit]` through `formatPreviewDollars`.
- Updated `restoreTrayPayoutStake` to find `[data-payout]` containers in the swapped root and matching root, so the bar stub and sheet hero both pick up the saved stake after a swap or first load.
- Removed `data-tray-payout` and `data-payout-preview` from the sheet hero along with the duplicate `data-decimal-odds` on its profit line; the click handler now resolves the tapped chip's `[data-payout]` container.
- Dropped the unused `formatPayoutPreviewLine` helper so one dollar formatter handles both surfaces.
- Added `TestAppJSPreviewStakeSyncsTheDockAndSheet` in `internal/web/static_test.go` and updated tray payout assertions in `pick_test.go`.

## Deviations

- Added a small `updatePayoutContainer` helper so `applyPreviewStake` and `restoreTrayPayoutStake` share the container update logic while `applyPreviewStake` still fans out to every payout container in the document.

## Open issues

- None.

## Next-phase notes

- Task 6 still owns folding the staircase into a `How chance adds up` disclosure, dropping the sheet's `Your picks` reply header, and updating the tray payout/review tests and `docs/reference/routes.md`.
- `data-payout` now lives on both the sheet hero container and the dock stub, with `data-decimal-odds` on each; `data-payout-label` and `data-payout-profit` are the only text hooks the script rewrites.

## Commit

feat(web): sync stake across bar and sheet

Tapping a preview stake in the sheet used to update only the tray text and leave the dock stub stale. Both surfaces now share the `data-payout` hooks and one dollar formatter so the bar follows a stake change without a server round trip.
