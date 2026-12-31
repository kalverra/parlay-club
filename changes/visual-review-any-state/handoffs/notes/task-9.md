# Task 9 notes

## Done

- Added `--full-page` to `phone-review`, with JSON and stderr summary fields `fullPage` and `pageHeight`, and documented it in `docs/guides/local-dev.md`.
- Added full-document capture to `screenshot` in `phone-harness.ts`: it marks fixed and sticky elements, injects a `position: static !important` style for that capture only, waits for layout, clips to the full document with `captureBeyondViewport`, and restores the page in a `finally` block.
- Kept ordinary viewport captures and `--clip` captures unchanged, and added harness unit tests covering full-page capture, style neutralization/restoration, and untouched viewport/clip behavior.
- Added review CLI tests for `--full-page` parsing and the `--clip` conflict.
- `npm run format`, `npm run typecheck`, `npm run lint`, `npm test`, and `mise run phone-review -- --scenario slip-history-lost --full-page --viewport compact` all pass; the review reported `pageHeight` 2039 with `fullPage: true`.

## Deviations

- `--full-page` and `--clip` are refused together in argument parsing. The design only said clip captures stay untouched; refusing the contradictory combination avoids silently ignoring one flag.

## Open issues

- None.

## Next-phase notes

- Phase 5 can add the `layout` block alongside the existing measurement blocks; `pageHeight` in the review payload comes from the full-page capture result, not from `measure`.
- Phase 6 can keep using `screenshot` without `fullPage`; the new `pageHeight` result field is additive and `null` for ordinary captures.

## Commit

feat(phone-review): capture full pages

Sticky headers and docks hide content in viewport screenshots, so review needs a whole-document capture that neutralizes fixed and sticky chrome only for that shot and reports the page height.
