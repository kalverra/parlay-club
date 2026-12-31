## Done

- Changed the `pick-detail` `Filters` disclosure wrapper and active `<summary>` from page-background tokens to `text-ink` / `text-chrome-muted` so the chip and panel stay readable on `bg-accent-soft` and `bg-surface` in the dark-page/light-card themes.
- Branched the disclosure chevron on `.FiltersActive` (`text-ink-muted` on the light active chip, `text-chrome-muted` on the dark inactive chrome chip) so both states keep contrast.
- Replaced `text-page-ink`, `text-page-muted`, and `hover:text-page-ink` with `text-ink`, `text-ink-muted`, and `hover:text-ink` on every label, filter link, summary, and color-key row inside the disclosure panel.
- Widened the `pick-slate` Signals/Windows chip wrapper from `space-y-1` to `space-y-2` so the compact chips' expanded `44px` hit areas meet in the gap instead of overlapping the visible chips above.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Compact `.ui-chip--compact` chips inside `.ui-strip` rows still need at least `8px` (`space-y-2`) vertical separation when stacked, because their `::after` hit areas extend `8px` above and below the visual chip.
- Other screens adopting the compact disclosure pattern should use ink tokens (`text-ink`, `text-ink-muted`) inside cards/panels and branch on active state to chrome tokens (`text-chrome-ink`, `text-chrome-muted`) on chrome backgrounds, not `text-page-*`.

## Commit

fix(pick-detail): fix filter contrast and chip gap

The `Filters` disclosure inherited page text tokens that vanished on light panel/chip backgrounds in three themes, the inactive chevron needed chrome-muted ink, and stacked compact slate strips overlapped their expanded touch targets.
