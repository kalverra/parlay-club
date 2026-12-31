# Phase 3 fix: Preserve sheet backdrop dispatch

## Done

- Kept sheet click handling in one ordered `handleSheetClick(target: Element): boolean` dispatcher called from
  `legacy.ts` at the original sheet position; it returns `true` only for branches that short-circuited the old handler
  and returns `false` for the `#tag-explain-dialog` and `#pickem-to-slip-dialog` backdrop branches after closing them,
  so the group-switcher and help-popover tail still runs.
- Added a function comment stating that `false` means "keep dispatching", not "nothing happened".
- Escaped the `data-focus-diag` value with `escapeAttrValue` before building the grade-drawer selector.
- Recorded the passing `mise run client-behavior` run (7 tests, 7 passed) in `task-8.md` and marked all four Phase 3
  rows retired in `source-test-map.md` with their replacement tests named.

## Deviations

None.

## Open issues

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement.

## Next-phase notes

- Keep sheet click branches behind `handleSheetClick` and call it from the single ordered document click dispatcher;
  do not register a second sheet click listener.
- A `false` return from `handleSheetClick` means the click was handled but the legacy dispatcher tail must still run.
- Any new selector interpolation in `features/sheets.ts` must use `escapeAttrValue` from `core/dom.ts`.

## Commit

fix(client): keep dispatching after sheet backdrop

The tag-explain and pickem backdrop branches never stopped the old click handler, so returning early made them leave the
group switcher and help popovers open. Returning false after closing those sheets restores the original tail behavior
while keeping one ordered sheet dispatcher.
