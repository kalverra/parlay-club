# Task 14 handoff

## Done

- Made `commitDraft` always pass `lockNow=true` to `Slips.CommitDraft`, ignoring any `lock` form field, and always kick export enrichment on success.
- Confirmed `commit-draft` is gone from the engagement allowlist and no template uses it; the template markers test passes with only `commit-draft-lock` remaining.
- Updated the `POST /slips/{id}/commit` row in `docs/reference/routes.md` to say it always locks a Draft slip.
- Updated the draft flow tests to post without a `lock` field and still assert the slip is stored `LOCKED`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Task 15 still owns the Draft slip entry in `GLOSSARY.md`, the draft paragraph in `docs/concepts/slips.md`, and any remaining docs copy that names the old save controls.

## Commit

feat(web): lock every draft commit

A cached draft tray should never be able to save a slip open now that the sheet offers one save action, so the handler always commits locked.
