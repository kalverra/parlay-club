## Done

- `[data-chance-explain]` now inherits color and font weight, so free pill triggers keep their chance-band ink instead of taking the unlayered drill-link accent color.
- `SlipPage.From` carries the return path for a slip render: `/slips/{id}` on the authenticated page and `/s/{token}` on the public share page, used by share-view chance triggers, autopsy links, leg review links, split-line links, and line-movement links.
- `versus-board` now receives `From` in its dict and uses it for all five free chance triggers, so revealed versus shares return public viewers to `/s/{token}` instead of the private slip.
- `live-panel` chance triggers return to `/live`, and `GamePropsView.From` uses `pickFromURL` when the props view carries a slip and `/build/games/{id}` otherwise.
- `docs/concepts/analyzer.md` now says "Every free chance badge explains itself."

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Shared slip renders read `.From` on `SlipPage` for return paths; share-only surfaces, including `versus-board`, should pass the public `/s/{token}` path through their dict or `slipPageOptions.from` rather than building `/slips/{id}`.
- The share, versus-share, live, and locked game-props fixtures assert their return paths.

## Commit

fix(web): anchor chance explains to their page

Free chance badges on public shares, live panels, and pick-board props were returning to pages the viewer could not open or did not come from. The render now carries each surface's own return path, and pill triggers keep their chance-band ink when they become links.
