## Done

- Added `--text-2xs: 0.6875rem` (11px, `0.9375rem` line-height) to `@theme` in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Converted all 420 `text-[8px]`, `text-[9px]`, `text-[10px]`, and `text-[11px]` classes across 19 templates in `web/templates/` (394 to `text-2xs`, and 26 lines, prices, Hit chance, and SVG chart `<text>` elements to `text-xs`), and updated the bottom nav in `web/templates/layout.html` to `text-2xs`.
- Updated SVG chart labels in `record_parts.html`, `record_group.html`, and `market_eval.html` to `text-xs` (12 SVG units) and shortened colliding labels (`Bailout`, `Donation`, `Low`/`B/C 73`/`High`, `Implied % (Longshots ↔ Chalk)`, `Expected hit %`).
- Shortened the bottom bar label for `TabRecord` in `internal/web/page.go` from `Record Book` to `Record` (keeping the `Record Book` page title) and updated `page_test.go`, `layout_test.go`, and `home_test.go`.
- Added `TestMinimumTextSizeFloor` in `internal/web/static_test.go` and documented the 11px floor and `Record` tab label in `docs/reference/routes.md`.

## Deviations

Changed the `TabRecord` label directly in `navTabs` (`internal/web/page.go`) instead of special-casing it in `layout.html`, since `Tab.Label()` is not used as a page title anywhere.

## Open issues

Manual visual checks at 360px across all three themes and slow 4G / 4x CPU timing comparison remain for closeout/browser verification.

## Next-phase notes

None. All four phases of `phone-basics` are implemented.
