# Phase 3 fix note

## Done

- Colored per-leg lint notes by severity with `.ui-leg-note[data-lint-severity="red"]` and `[data-lint-severity="green"]` rules, regenerated `web/static/app.css`, and dropped the unused `TrayLintBadgeView.Class` field with its stale badge comment.
- Tightened the summary tag guard regex in `internal/web/pick_tray_row_test.go` so it requires a letter to start a tag name, keeping `<1%` chance text from reading as markup.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The leg-note default color remains the warning ink for the Rip Off value verdict; lint findings override it through `data-lint-severity`.

## Commit

fix(tray): color leg findings by severity

Per-leg construction notes all rendered in the warning ink, making red conflicts look yellow and green stacks read as warnings. Severity-specific note colors restore the red/green distinction, and the disclosure guard no longer mistakes a `<1%` longshot pill for a tag.
