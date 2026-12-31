## Done

- Wrapped the mobile Price Tags rows in `record_parts.html` in a `.ui-card.ui-row-list.overflow-hidden` container so rows sit on the card surface with hairline dividers instead of on the page canvas.
- Added `ui-row-item` (and the shared compact `gap-2.5 sm:gap-3` spacing) to `record-versus-slip-rows` so Versus history rows get the dividers drawn by their `.ui-row-list` parent.
- Ran the Record and template tests in `internal/web`; they pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Any future `ui-row-list` container needs every direct row sibling to carry `ui-row-item`, or dividers disappear.
- Keep row lists that hold variable-height content inside `.ui-card` so dark-canvas themes keep readable text contrast.

## Commit

fix(record): restore price tag surface and versus dividers

The Phase 4 sweep left the mobile Price Tags list on the page canvas in dark themes and dropped the row divider class from Versus match rows. Restoring the card wrapper and row item class keeps both lists readable and consistent with the shared hairline row primitive.
