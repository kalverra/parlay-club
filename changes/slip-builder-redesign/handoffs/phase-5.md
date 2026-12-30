# Phase 5: Phase 5: One save

## Done

### Task 13: Replace the two commit buttons with `Save slip` (`lock=1`…

- Replaced the draft tray's `Save & lock` and `Save open` buttons with one `Save slip` button carrying `name="lock" value="1"` and `data-track="commit-draft-lock"`, and added the lock note under it.
- Renamed `Clear draft` to `Clear all selections` while keeping the existing discard form and `discard-draft` tracking name.
- Updated `draft_slips_test.go` to assert the single save control, the lock note, the renamed clear action, and a stored `LOCKED` status on the post-removal commit path.

### Task 14: Make `commitDraft` always commit locked, remove `commit-draft` from the engagement…

- Made `commitDraft` always pass `lockNow=true` to `Slips.CommitDraft`, ignoring any `lock` form field, and always kick export enrichment on success.
- Confirmed `commit-draft` is gone from the engagement allowlist and no template uses it; the template markers test passes with only `commit-draft-lock` remaining.
- Updated the `POST /slips/{id}/commit` row in `docs/reference/routes.md` to say it always locks a Draft slip.
- Updated the draft flow tests to post without a `lock` field and still assert the slip is stored `LOCKED`.

### Task 15: Correct the Draft slip entry in `GLOSSARY.md`, whose sentence about committing as open…

- Corrected the Draft slip entry in `GLOSSARY.md` so it says drafts commit as a `LOCKED` slip, not `OPEN` or `LOCKED`.
- Rewrote the draft paragraph in `docs/concepts/slips.md` for the single **Save slip** action, its lock note, and **Clear all selections**.

### Phase review fix

- Dropped the unused `data-draft-lock-note` hook from the draft tray lock line.
- Removed the duplicate `commitForm2` from `draft_slips_test.go`; the second commit request reuses `commitForm`.
- Added the `# Task 15 handoff` title to `task-15.md`.

## Deviations

### Task 13

- Removed `commit-draft` from the engagement allowlist now instead of leaving it for Task 14, because the template markers test fails if an allowlisted tap is no longer used anywhere.

### Task 14

- None.

## Open issues

### Task 13

- None.

### Task 14

- None.

## Next-phase notes

### Task 13

- Task 14 still owns making `commitDraft` always commit locked (ignoring the `lock` field) and updating the commit row in `docs/reference/routes.md`.
- Task 15 still owns the Draft slip glossary entry, the draft paragraph in `docs/concepts/slips.md`, and any remaining docs copy that names the old save controls.

### Task 14

- Task 15 still owns the Draft slip entry in `GLOSSARY.md`, the draft paragraph in `docs/concepts/slips.md`, and any remaining docs copy that names the old save controls.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/draft_slips_test.go`
- `internal/web/engagement.go`
- `internal/web/slips.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-13, task-14, task-15, phase-5-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 4.8s, test 7s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
