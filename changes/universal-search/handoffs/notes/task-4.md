# Task 4 handoff

## Done

- Wired the signed-in `#universal-search-trigger`, close button, backdrop, and cancel events to `openModalSheet` / `closeModalSheet`; opening clears the query, focuses the input, and fires `search-open` on `document.body` for the empty-query quick browse.
- Added `Cmd/Ctrl+K` and `/` shortcuts with open-dialog guards and editable-field checks, plus `ArrowDown` / `ArrowUp` highlight cycling and `Enter` activation across `[data-search-option]` results while maintaining `aria-activedescendant`.
- Closed the search dialog on `search-leg-added` with a success toast, and handed off cleanly to `#bet-add-dialog` or the pick-swap sheet before opening them, mapping return focus from dialog controls back to the header trigger.
- Added static JS coverage in `internal/web/static_test.go` for the modal lifecycle, shortcuts, keyboard navigation, auto-close, and sheet handoff.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 can remove `#pick-q`, `#pick-detail-q`, `fieldQ`, and the retired pick-suggest combobox code while keeping the shared `[data-search-combobox]` controller for `#research-q`.
- The universal search result hooks (`[data-search-option]`, `[data-close-search-on-add]`, `[data-close-search-dialog]`) are now live in `web/static/app.js`; keep those names when updating the results partial or templates.
- Search closes itself before opening `#bet-add-dialog` and `#pick-swap-body`, and `modalTriggerOutsideSearch` translates return focus to `#universal-search-trigger` when the request originated inside the dialog.

## Commit

feat(search): wire dialog shortcuts and result actions

People need to open, navigate, and act on search results without a mouse or stacked sheets. This taps the header dialog into the shared modal lifecycle so keyboard users can search and add legs, and sheet handoffs return focus safely to the header trigger.
