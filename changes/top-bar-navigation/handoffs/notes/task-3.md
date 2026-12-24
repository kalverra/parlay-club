# Task 3: Add the trail to `app.js`, with `data-trail-skip` on the new slip form and Go checks on the markup it depends on. Document the arrow, the trail, and the parent rule in `docs/reference/routes.md`.

## Done

- Added the `pc_trail` `sessionStorage` trail to `web/static/app.js`: main screens reset it, inner screens cut or append by path, the cap is 20, the arrow points at the previous entry when present, and the server parent link stays as the fallback. Saved URLs refresh on `htmx:pushedIntoHistory` and `pagehide`, pages without the app header clear the trail, and stored URLs are restricted to single-slash paths.
- Marked the layout header with `data-app-header` and the creating page's root section with `data-trail-skip`, so the script can identify app pages and skip `/slips/new` in the trail.
- Added Go checks for the trail markup: layout header marker presence/absence, `/slips/new` skip marker in both form and empty states, route-table assertions that every signed-in full page has one header and only the new slip page skips the trail, and checks that `app.js` reads the new selectors and events.
- Documented the arrow, parent table, trail rules, skip marker, URL refresh hooks, and storage fallback in `docs/reference/routes.md`, and replaced the stale page-level back-link wording there.

## Deviations

- Put `data-trail-skip` on the creating page's outer `<section>` instead of only on the `<form>`, so the no-upcoming-games empty state at `/slips/new` also skips the trail.
- Raised `docs/reference/routes.md`'s `max_lines` budget from 775 to 805 with a reason, because the parent table and trail contract pushed the reference past the old cap.

## Open issues

- The design's by-hand checks at 360 px in all three themes and in the installed iPhone and Android app still need a person.

## Next-phase notes

None; this is the last task in the design.

## Commit

feat(nav): add back arrow trail for inner screens

Keep a per-tab screen trail in app.js so the header back arrow returns to the screen the person came from, including filter URLs, while the server parent link remains the fallback without storage. Document the arrow, trail, and parent rule and cover the markup hooks with tests.
