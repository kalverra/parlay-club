## Done

- Added the Signals screen on its `Good Price` tab (`?sig=good_price`) to `scripts/phone-audit.mjs`.
- Measured every visible `[data-signal-row]` against the existing row height limits (64px at 412+, 80px at 360) and the first row's top against 128px from the top of the page, failing when no row is rendered.
- Fixed the Signals note layout so the first row starts within the 128px budget; all 210 checks pass across all themes, including the Good Price route.

## Deviations

- The note template used `<p>` around `term-tip`, whose `<details>` element is invalid inside a paragraph. Browsers auto-closed the `<p>`, left an empty paragraph, and pushed the first row to 159px. Changed the note to a flex `<div>` with baseline alignment; `go generate ./...` refreshed `web/static/app.css` for the new utility classes.

## Open issues

- None.

## Next-phase notes

- `scripts/phone-audit.mjs` now discovers the Signals route from the seeded sandbox slip and adds one route (`name: "Signals"`), so future layout changes to the screen are checked automatically.
- The audit checks visible `[data-signal-row]` heights and the first row's top only; reason clipping and `Filters` disclosure geometry at 360px remain manual checks.

## Commit

test(audit): audit the Signals screen

Add the Good Price tab to the phone audit with row-height and first-row-offset checks, and fix the note markup so the first leg starts within the layout budget.
