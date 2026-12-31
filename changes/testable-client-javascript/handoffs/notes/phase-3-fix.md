# Phase 3 fix: Unify sheet click dispatch

## Done

- Moved sheet click handling into an exported `handleSheetClick(target: Element): boolean` in
  `web/client/features/sheets.ts` and called it at the original sheet position inside `legacy.ts`'s click handler,
  returning when it reports handled so sheet clicks no longer reach the search, share, group-switcher, or help-popover
  branches.
- Escaped the `data-focus-diag` value with `escapeAttrValue` before building the `[data-diag-row]` selector in
  `openGradeDrawer`.
- Recorded the passing `mise run client-behavior` run (7 tests, 7 passed) in
  `changes/testable-client-javascript/handoffs/notes/task-8.md`.
- Marked all four Phase 3 rows retired in `changes/testable-client-javascript/source-test-map.md` and named each
  replacement test.

## Deviations

None.

## Open issues

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement.

## Next-phase notes

- Keep sheet click branches behind `handleSheetClick` and call it from the single ordered document click dispatcher;
  do not register a second sheet click listener.
- Any new selector interpolation in `features/sheets.ts` must use `escapeAttrValue` from `core/dom.ts`.

## Commit

fix(client): unify sheet click dispatch

Sheet clicks were handled by a separate listener, so they could fall through to the search, share, and popover tail
and close unrelated UI. Routing them through one ordered dispatcher preserves the original early returns, and escaping
the grade-drawer selector prevents malformed attributes from throwing.
