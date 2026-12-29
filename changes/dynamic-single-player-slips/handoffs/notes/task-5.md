## Done

- Added `GET /slips/draft`, `POST /slips/{id}/commit`, `POST /slips/{id}/discard`, and `GET /slips/{id}` draft redirect to `/slips/{id}/pick` in `internal/web/slips.go`, plus `slips.NextDefaultSlipName` in `internal/slips/rules.go`.
- Added `renderPartialStatus` and `draftCommitErrorMessage` so commit validation failures (empty draft, duplicate name, kicked-off game) re-render `#pick-tray` inline with HTTP 422 and keep the user's entered name.
- Adapted `internal/web/pick.go` (`pickLegLimit`, `IsDraft`, `DefaultSlipName`, `DraftName`, `DraftError`, `buildTrayLegs`) and `IsEditable()` checks across pick board, slate, detail, dock, tray, refresh, highlights, and SSE live URL so drafts stay editable up to `slips.MaxDraftLegs` (20) and kicked-off legs remain removable in the tray.
- Updated `web/templates/pick.html` (Draft badge) and `web/templates/partials.html` (`pick-dock` and `pick-tray` unbounded pick count, Make slip/Review CTA, inline Save & lock / Save open form, Clear draft button).
- Registered `/slips/draft` in `internal/web/client_timing.go`, `web/static/app.js`, `internal/web/engagement_test.go`, and `cmd/server/navigation_test.go`, added `commit-draft`, `commit-draft-lock`, and `discard-draft` to `engagementTapNames`, enabled HTMX 422 swap for `#pick-tray` in `web/static/app.js`, and added handler tests in `internal/web/draft_slips_test.go`.

## Deviations

- Added an `htmx:beforeSwap` allowance for HTTP 422 responses targeting `#pick-tray` in `web/static/app.js` so HTMX actually swaps the inline commit error banner.
- Added `slips.NextDefaultSlipName` wrapping the existing unexported `nextDefaultSlipName` so the draft tray prefills the same default week label used by `CommitDraft`.

## Open issues

None.

## Next-phase notes

Task 6 can wire `GET /slips/draft?week={id}` into the solo group week page (`internal/web/home.go`, `web/templates/week.html`), add `POST /slips/draft/legs` and `add-to-draft` in Research's `bet-add-sheet` (`internal/web/research.go`, `web/templates/partials.html`, `internal/web/engagement.go`), and update `docs/concepts/slips.md`, `docs/reference/routes.md`, and `GLOSSARY.md`.
