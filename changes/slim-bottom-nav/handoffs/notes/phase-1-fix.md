# Phase 1 fix note

## Done

- Added an `Icon` field to `NavTab` and assigned icon names on `navTabs` (`calendar`, `signal`, `build`), so the bottom bar no longer keys icon rendering off raw `Tab` string literals.
- Replaced the one-line SVG conditionals in `web/templates/layout.html` with one multi-line `{{define}}` block per tab icon (`tab-icon-calendar`, `tab-icon-signal`, `tab-icon-build`).
- Removed the redundant `require.LessOrEqual(t, len(tabs), 5)` assertion from `internal/web/page_test.go`; the package-internal cap test remains the max-5 guard.
- Restored Record Book reachability coverage in `internal/web/home_test.go` by asserting the Week page's Group Record card links to `href="/record?season=`.

## Deviations

None.

## Open issues

- Phase 2 still needs to set `TabWeek` and a back link on `/pickem`, add a back link on `/record`, add `GET /groups/{id}/record`, add Week and Record Book links on `/groups` cards, and update living docs under `docs/`.

## Next-phase notes

- Tab icons are now selected by `NavTab.Icon` values `calendar`, `signal`, and `build`, which must match the `tab-icon-*` template blocks in `web/templates/layout.html`. Adding a bottom tab means setting both its icon name and its template block.
- The icon template blocks live in `web/templates/layout.html`, which every full-page render parses, so they are available to all layouts that render the bottom bar.

## Commit

refactor(nav): carry tab icons with nav metadata

Keying icons off tab markup literals meant renaming a tab could silently drop its glyph, and the bottom-bar cap test repeated a hardcoded literal. Tab metadata now owns each icon, and the Week test asserts the Record Book card link directly.
