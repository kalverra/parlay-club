# Phase 4: Phase 4: Capture the whole page

## Done

### Task 9: Add `--full-page` to `scripts/phone-review.ts` and a full-document capture to…

- Added `--full-page` to `phone-review`, with JSON and stderr summary fields `fullPage` and `pageHeight`, and documented it in `docs/guides/local-dev.md`.
- Added full-document capture to `screenshot` in `phone-harness.ts`: it marks fixed and sticky elements, injects a `position: static !important` style for that capture only, waits for layout, clips to the full document with `captureBeyondViewport`, and restores the page in a `finally` block.
- Kept ordinary viewport captures and `--clip` captures unchanged, and added harness unit tests covering full-page capture, style neutralization/restoration, and untouched viewport/clip behavior.
- Added review CLI tests for `--full-page` parsing and the `--clip` conflict.
- `npm run format`, `npm run typecheck`, `npm run lint`, `npm test`, and `mise run phone-review -- --scenario slip-history-lost --full-page --viewport compact` all pass; the review reported `pageHeight` 2039 with `fullPage: true`.

## Deviations

### Task 9

- `--full-page` and `--clip` are refused together in argument parsing. The design only said clip captures stay untouched; refusing the contradictory combination avoids silently ignoring one flag.

## Open issues

### Task 9

- None.

## Next-phase notes

### Task 9

- Phase 5 can add the `layout` block alongside the existing measurement blocks; `pageHeight` in the review payload comes from the full-page capture result, not from `measure`.
- Phase 6 can keep using `screenshot` without `fullPage`; the new `pageHeight` result field is additive and `null` for ordinary captures.

## Files touched

- `docs/guides/local-dev.md`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-review.test.ts`
- `scripts/phone-review.ts`

## Run log

- Mode: 
- Checkpoints: task-9
- Verify: verify passed: gv-fix 200ms, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
