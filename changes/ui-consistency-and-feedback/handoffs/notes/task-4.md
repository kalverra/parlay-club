## Done

- Aligned `.ui-ticket-cell` and `.ui-market-btn` on one surface grammar: shared 44px minimum height, fill/rail states (`fair`, `good`, `ripoff`, `picked`), and the existing bottom 2px chance meter; extended `web/embed_test.go` coverage for the compiled classes and shared selectors.
- Migrated BestFits cards and the highlights strip onto `.ui-ticket-card` header/row structure with `.ui-btn--primary` / `.ui-btn--secondary` actions, and switched shelf risk and highlight risk/target controls to `.ui-segmented`.
- Standardized Draft/status badges and primary, secondary, and destructive buttons across `pick.html`, `week.html`, `groups.html`, `bankroll.html`, `profile.html`, `pickem.html`, and `layout.html`.
- Added `internal/web/template_components_test.go` and updated the shelf, highlights, and CSS tests to lock in the shared components; regenerated `web/static/app.css`.

## Deviations

The design described QuickPicks, Finish, and Stack as already using `.ui-btn--primary`; they still had ad-hoc accent buttons, so I migrated those shelf and Starter Bases actions to `.ui-btn ui-btn--primary ui-btn--sm` as well so the whole shelf speaks one grammar.

## Open issues

`.ui-ticket-card` clips overflow, so popover or disclosure content added inside the BestFits or highlights cards later must render outside the card or relax that overflow.

## Next-phase notes

- Draft uses `.ui-badge`; status pills (`Auto-updating`, `Live`, `Active`, `Always on`) use `.ui-badge--pill`; bankroll preset chips use `.ui-chip` with `aria-pressed`.
- Highlights risk and target controls plus the Finish risk chips are now `.ui-segmented > button` controls using `aria-pressed`; touch-floor work can target them like other segmented controls.
- The highlights strip outer panel is now `.ui-ticket-card p-4`; `TestHighlightsStripTicketCardAndParlayLayout` pins that class and the new `ui-btn` action classes.
- If more templates adopt `.ui-badge`/`.ui-btn`/`.ui-chip`, extend `TestTemplatesUseSharedStatusBadgesAndButtons` rather than adding one-off assertions.

## Commit

feat(ui): unify pick cells and shelf cards

Pick boards and Market Table buttons now share one surface grammar, and the featured shelf and highlights cards use the same ticket card and button primitives. Standardizing badges and actions across the top screens keeps every theme consistent before the global feedback layer lands.
