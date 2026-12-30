# Task 13 handoff

## Done

- Replaced the draft tray's `Save & lock` and `Save open` buttons with one `Save slip` button carrying `name="lock" value="1"` and `data-track="commit-draft-lock"`, and added the lock note under it.
- Renamed `Clear draft` to `Clear all selections` while keeping the existing discard form and `discard-draft` tracking name.
- Updated `draft_slips_test.go` to assert the single save control, the lock note, the renamed clear action, and a stored `LOCKED` status on the post-removal commit path.

## Deviations

- Removed `commit-draft` from the engagement allowlist now instead of leaving it for Task 14, because the template markers test fails if an allowlisted tap is no longer used anywhere.

## Open issues

- None.

## Next-phase notes

- Task 14 still owns making `commitDraft` always commit locked (ignoring the `lock` field) and updating the commit row in `docs/reference/routes.md`.
- Task 15 still owns the Draft slip glossary entry, the draft paragraph in `docs/concepts/slips.md`, and any remaining docs copy that names the old save controls.

## Commit

feat(web): replace draft saves with Save slip

Drafts need one save action that cannot leave a slip open by accident, and the old draft wording should match the new bar and sheet vocabulary.
