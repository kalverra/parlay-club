# Task 12 handoff

## Done

- Clarified the Co-Op dock and tray paragraph in `docs/concepts/slips.md`: the tiles and hero cover the whole shared ticket while the sheet's leg rows stay the viewer's own, and an empty ticket shows the empty-state copy.
- Updated the construction linter paragraph to match the tray: only findings naming a viewer leg appear, with yellow findings as slip-wide heads-up lines and red/green findings under their leg rows.

## Deviations

- Task 11 had already rewritten the main Co-Op dock, tray, and ladder paragraph; this task tightened its shared-ticket wording and fixed the remaining stale tray-linter sentence.

## Open issues

- None.

## Next-phase notes

- Phase 5 still owns the single `Save slip` action, removing `commit-draft` from the allowlist, making `commitDraft` always commit locked, and updating the Draft slip entries in `GLOSSARY.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

## Commit

docs(slips): finish Co-Op ticket wording

The shared-ticket docs needed the sheet's viewer-only leg rows and the tray's filtered heads-up findings called out so the Co-Op behavior reads clearly next to the bar and hero.
