# Task 2 handoff

## Done

- Added `Page.Back *BackLink` and replaced the header's home button with a `data-back` arrow labeled "Back" whenever `Back` is set. Main screens and the join page keep the home button.
- Set the parent on every inner full-page route: slips and new slip to the group's week page, manage and pick to the slip, slip player to the pick board (honoring a safe `return`), standalone player to a safe `return` or `/research`, bet research to a safe `from` or `/research`, member to `/record` with the same mode and season, recap to `/record`, docs hub to a safe `from` or `/`, docs pages (including the guide alias) to a safe `from` or `/docs`, `/me` and `/groups` to `/`, and sandbox controls to `/`.
- Removed the page-level back links from the manage, pick, player, bet, member, recap, docs, guide, and market-eval templates. The in-screen "← Games" and "← All bets" links stay.
- Added `cmd/server/navigation_test.go`, which renders every signed-in full-page route through the real mux and checks for exactly one home button or back arrow with the expected parent, covers outside `from`/`return` fallbacks, and scans registered GET routes so an uncategorized route fails the test.
- Updated existing docs, market-eval, player, layout, and record tests to assert the header arrow and its safe fallbacks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The layout header now also renders when only `Page.Back` is set, so page-level tests without a user still see the arrow.
- The new GET route completeness check in `cmd/server/navigation_test.go` requires every new signed-in full-page GET pattern to be added to its route table, or every partial/redirect/API GET pattern to be added to `nonPageGETRoutes`.
- Phase 2 still needs the `app.js` trail, `data-trail-skip` on the new slip form, Go checks on the markup the trail depends on, and the docs update for the arrow, trail, and parent rule in `docs/reference/routes.md`.

## Commit

feat(web): add back arrow for inner screens

Inner screens had scattered page-level back links and no consistent parent to return to. Moving the parent into the shared header gives every inner route one back control with a safe fallback while main screens keep the home button.
