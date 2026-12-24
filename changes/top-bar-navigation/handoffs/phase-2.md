# Phase 2: Phase 2: Back arrow

## Done

### Task 2: Add `Page.Back` and the arrow, set a parent on every inner screen, and remove the…

- Added `Page.Back *BackLink` and replaced the header's home button with a `data-back` arrow labeled "Back" whenever `Back` is set. Main screens and the join page keep the home button.
- Set the parent on every inner full-page route: slips and new slip to the group's week page, manage and pick to the slip, slip player to the pick board (honoring a safe `return`), standalone player to a safe `return` or `/research`, bet research to a safe `from` or `/research`, member to `/record` with the same mode and season, recap to `/record`, docs hub to a safe `from` or `/`, docs pages (including the guide alias) to a safe `from` or `/docs`, `/me` and `/groups` to `/`, and sandbox controls to `/`.
- Removed the page-level back links from the manage, pick, player, bet, member, recap, docs, guide, and market-eval templates. The in-screen "← Games" and "← All bets" links stay.
- Added `cmd/server/navigation_test.go`, which renders every signed-in full-page route through the real mux and checks for exactly one home button or back arrow with the expected parent, covers outside `from`/`return` fallbacks, and scans registered GET routes so an uncategorized route fails the test.
- Updated existing docs, market-eval, player, layout, and record tests to assert the header arrow and its safe fallbacks.

### Task 3: Add the trail to `app.js`, with `data-trail-skip` on the new slip form and Go checks on…

- Added the `pc_trail` `sessionStorage` trail to `web/static/app.js`: main screens reset it, inner screens cut or append by path, the cap is 20, the arrow points at the previous entry when present, and the server parent link stays as the fallback. Saved URLs refresh on `htmx:pushedIntoHistory` and `pagehide`, pages without the app header clear the trail, and stored URLs are restricted to single-slash paths.
- Marked the layout header with `data-app-header` and the creating page's root section with `data-trail-skip`, so the script can identify app pages and skip `/slips/new` in the trail.
- Added Go checks for the trail markup: layout header marker presence/absence, `/slips/new` skip marker in both form and empty states, route-table assertions that every signed-in full page has one header and only the new slip page skips the trail, and checks that `app.js` reads the new selectors and events.
- Documented the arrow, parent table, trail rules, skip marker, URL refresh hooks, and storage fallback in `docs/reference/routes.md`, and replaced the stale page-level back-link wording there.

## Deviations

### Task 3

- Put `data-trail-skip` on the creating page's outer `<section>` instead of only on the `<form>`, so the no-upcoming-games empty state at `/slips/new` also skips the trail.
- Raised `docs/reference/routes.md`'s `max_lines` budget from 775 to 805 with a reason, because the parent table and trail contract pushed the reference past the old cap.

## Open issues

### Task 3

- The design's by-hand checks at 360 px in all three themes and in the installed iPhone and Android app still need a person.

## Next-phase notes

### Task 2

- The layout header now also renders when only `Page.Back` is set, so page-level tests without a user still see the arrow.
- The new GET route completeness check in `cmd/server/navigation_test.go` requires every new signed-in full-page GET pattern to be added to its route table, or every partial/redirect/API GET pattern to be added to `nonPageGETRoutes`.
- Phase 2 still needs the `app.js` trail, `data-trail-skip` on the new slip form, Go checks on the markup the trail depends on, and the docs update for the arrow, trail, and parent rule in `docs/reference/routes.md`.

### Task 3

None; this is the last task in the design.

## Files touched

- `cmd/server/navigation_test.go`
- `cmd/server/sandbox.go`
- `docs/reference/routes.md`
- `internal/groups/handlers.go`
- `internal/web/analyzer.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/layout_test.go`
- `internal/web/manage.go`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `internal/web/navigation_test.go`
- `internal/web/page.go`
- `internal/web/pick.go`
- `internal/web/player.go`
- `internal/web/recap.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/static/app.js`
- `web/templates/analyzer_guide.html`
- `web/templates/docs.html`
- `web/templates/layout.html`
- `web/templates/market_eval.html`
- `web/templates/pick.html`
- `web/templates/player.html`
- `web/templates/recap.html`
- `web/templates/record_member.html`
- `web/templates/research_bet.html`
- `web/templates/slip.html`
- `web/templates/slip_manage.html`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix changed: docs/reference/routes.md, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
