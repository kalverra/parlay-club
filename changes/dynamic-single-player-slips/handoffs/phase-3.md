# Phase 3: Phase 3: Draft-first pick board, solo week page, and Research entry points

## Done

### Task 5: Add `GET /slips/draft`, `POST /slips/{id}/commit`, `POST /slips/{id}/discard`, and…

- Added `GET /slips/draft`, `POST /slips/{id}/commit`, `POST /slips/{id}/discard`, and `GET /slips/{id}` draft redirect to `/slips/{id}/pick` in `internal/web/slips.go`, plus `slips.NextDefaultSlipName` in `internal/slips/rules.go`.
- Added `renderPartialStatus` and `draftCommitErrorMessage` so commit validation failures (empty draft, duplicate name, kicked-off game) re-render `#pick-tray` inline with HTTP 422 and keep the user's entered name.
- Adapted `internal/web/pick.go` (`pickLegLimit`, `IsDraft`, `DefaultSlipName`, `DraftName`, `DraftError`, `buildTrayLegs`) and `IsEditable()` checks across pick board, slate, detail, dock, tray, refresh, highlights, and SSE live URL so drafts stay editable up to `slips.MaxDraftLegs` (20) and kicked-off legs remain removable in the tray.
- Updated `web/templates/pick.html` (Draft badge) and `web/templates/partials.html` (`pick-dock` and `pick-tray` unbounded pick count, Make slip/Review CTA, inline Save & lock / Save open form, Clear draft button).
- Registered `/slips/draft` in `internal/web/client_timing.go`, `web/static/app.js`, `internal/web/engagement_test.go`, and `cmd/server/navigation_test.go`, added `commit-draft`, `commit-draft-lock`, and `discard-draft` to `engagementTapNames`, enabled HTMX 422 swap for `#pick-tray` in `web/static/app.js`, and added handler tests in `internal/web/draft_slips_test.go`.

### Task 6: Wire solo group week pages (`internal/web/home.go`, `web/templates/week.html`) to lead…

- Wired solo group week pages (`internal/web/home.go`, `web/templates/week.html`) to lead with `+ Build a slip` (linking to `/slips/draft?week={id}`), add a `Custom / recurring` link under Recurring schedules, and render a dashed `Draft in progress` card with `Resume draft`, live combined odds and `$10 profits $X` summary, and `Discard` when the draft has picks.
- Added `POST /slips/draft/legs` in `internal/web/slips.go`, validating the leg before calling `FindOrCreateDraftSlip`, redirecting straight to `/slips/{draftID}/pick` for a new draft or `open=1`, and honoring `return` when adding to an existing draft.
- Updated Research's `betAddSheet` (`internal/web/research.go`, `web/templates/partials.html`) to show `+ Start a draft` or `+ Add to draft (N picks)` in solo groups when the game has not kicked off, and registered `add-to-draft` in `internal/web/engagement.go`.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, and `GLOSSARY.md` (adding `Draft slip`), and bumped `docs/concepts/slips.md` `budget.max_lines` from 790 to 815 so `good-vibes docs lint` passes with 0 errors.
- Added handler tests in `internal/web/draft_slips_test.go` covering solo vs. multiplayer week pages, the `Resume draft` card, `bet-add-sheet`, and `POST /slips/draft/legs` redirect behavior; updated solo-group expectations in `internal/web/home_test.go` and `internal/web/research_test.go`.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 5

- Added an `htmx:beforeSwap` allowance for HTTP 422 responses targeting `#pick-tray` in `web/static/app.js` so HTMX actually swaps the inline commit error banner.
- Added `slips.NextDefaultSlipName` wrapping the existing unexported `nextDefaultSlipName` so the draft tray prefills the same default week label used by `CommitDraft`.

### Task 6

- `POST /slips/draft/legs` lives in `slipHandlers` (`internal/web/slips.go`) rather than `researchHandlers` so it reuses `legFromForm`, `requireActor`, `redirect`, and `respondError` without duplicating them.
- Kept the literal `+ ` prefix in `bet-add-sheet` HTML (`+ {{.DraftAction}}`) to avoid `html/template` escaping `+` as `&#43;`.
- Used `slips.LoadPicks(..., slips.GamesNever)` instead of `Store.LegsForSlip` in `home.go` and `research.go` to satisfy `TestWebDoesNotReadRawSlipLegs`.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 can wire `GET /slips/draft?week={id}` into the solo group week page (`internal/web/home.go`, `web/templates/week.html`), add `POST /slips/draft/legs` and `add-to-draft` in Research's `bet-add-sheet` (`internal/web/research.go`, `web/templates/partials.html`, `internal/web/engagement.go`), and update `docs/concepts/slips.md`, `docs/reference/routes.md`, and `GLOSSARY.md`.

### Task 6

All Phase 3 tasks are complete. Ready for phase review and verification.

## Files touched

- `GLOSSARY.md`
- `cmd/server/navigation_test.go`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/slips/rules.go`
- `internal/web/client_timing.go`
- `internal/web/draft_slips_test.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/home.go`
- `internal/web/home_test.go`
- `internal/web/pick.go`
- `internal/web/player.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 7.3s, test 6.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 2
