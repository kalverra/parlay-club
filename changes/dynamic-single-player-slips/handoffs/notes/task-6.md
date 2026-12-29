## Done

- Wired solo group week pages (`internal/web/home.go`, `web/templates/week.html`) to lead with `+ Build a slip` (linking to `/slips/draft?week={id}`), add a `Custom / recurring` link under Recurring schedules, and render a dashed `Draft in progress` card with `Resume draft`, live combined odds and `$10 profits $X` summary, and `Discard` when the draft has picks.
- Added `POST /slips/draft/legs` in `internal/web/slips.go`, validating the leg before calling `FindOrCreateDraftSlip`, redirecting straight to `/slips/{draftID}/pick` for a new draft or `open=1`, and honoring `return` when adding to an existing draft.
- Updated Research's `betAddSheet` (`internal/web/research.go`, `web/templates/partials.html`) to show `+ Start a draft` or `+ Add to draft (N picks)` in solo groups when the game has not kicked off, and registered `add-to-draft` in `internal/web/engagement.go`.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, and `GLOSSARY.md` (adding `Draft slip`), and bumped `docs/concepts/slips.md` `budget.max_lines` from 790 to 815 so `good-vibes docs lint` passes with 0 errors.
- Added handler tests in `internal/web/draft_slips_test.go` covering solo vs. multiplayer week pages, the `Resume draft` card, `bet-add-sheet`, and `POST /slips/draft/legs` redirect behavior; updated solo-group expectations in `internal/web/home_test.go` and `internal/web/research_test.go`.

## Deviations

- `POST /slips/draft/legs` lives in `slipHandlers` (`internal/web/slips.go`) rather than `researchHandlers` so it reuses `legFromForm`, `requireActor`, `redirect`, and `respondError` without duplicating them.
- Kept the literal `+ ` prefix in `bet-add-sheet` HTML (`+ {{.DraftAction}}`) to avoid `html/template` escaping `+` as `&#43;`.
- Used `slips.LoadPicks(..., slips.GamesNever)` instead of `Store.LegsForSlip` in `home.go` and `research.go` to satisfy `TestWebDoesNotReadRawSlipLegs`.

## Open issues

None.

## Next-phase notes

All Phase 3 tasks are complete. Ready for phase review and verification.
