## Done

- `openStandaloneTermTip` reads `data-term-drill-context`, `data-term-drill-link`, and `data-term-drill-href`, builds the root card state with the matching entry context note and one extra link, and renders both in the floating card.
- `renderTermTipState` renders extra links as `[data-term-tip-link]` above the glossary link, removes them when a drill state has none, skips them when locating the glossary link, and rewrites their hrefs with the current screen.
- `termHrefWithFrom` now also matches `/docs` itself so `/docs#sys-live` gets the return path, not only `/docs/...` links.
- A new `htmx:beforeSwap` listener closes floating standalone cards before a swap can detach their trigger.
- Static tests cover the context and link attributes, extra-link rendering and rewriting, `/docs` return paths, and the `htmx:beforeSwap` close listener.

## Deviations

- The design said `rewriteTermHrefs` already gives the extra link a return path because it starts with `/docs/`, but the live link target `/docs#sys-live` has pathname `/docs`, not `/docs/`. `termHrefWithFrom` now accepts the exact `/docs` pathname as well as `/docs/` children.

## Open issues

None.

## Next-phase notes

- Task 3's client guard is still open; this task only added the standalone path and swap close behavior.
- Task 4 triggers should supply raw `/docs/...` or `/docs#sys-live` hrefs in `data-term-drill-href` and matching keys in `data-term-drill-context` (`leg`, `leg-implied`, `live`, `combined`, `combined-implied`); the card adds the current screen's `?from=` during render.
- Drilling from a standalone badge card to another term clears the badge context note and extra link, and Back restores the root state with both.

## Commit

feat(terms): show context and link in card

Explain badges need the standalone card to say what that badge's percent means and offer a calibration link that returns to the screen the person came from. The card also needs to disappear before an HTMX swap removes the badge it is anchored to.
