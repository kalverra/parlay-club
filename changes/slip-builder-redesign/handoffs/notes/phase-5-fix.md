# Phase 5 fix note

## Done

- Dropped the unused `data-draft-lock-note` hook from the draft tray lock line.
- Removed the duplicate `commitForm2` from `draft_slips_test.go`; the second commit request reuses `commitForm`.
- Added the `# Task 15 handoff` title to `task-15.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(draft): drop dead lock note hook

The draft tray carried a data attribute nothing read, and the second commit test rebuilt the same form it already had. Removing both keeps the single-save footer and its test honest.
