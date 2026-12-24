## Done

- Added `--mode-solo-*`, `--mode-coop-*`, and `--mode-versus-*` tokens to `paper-turf`, `redzone`, and `almanac` in `web/tailwind/input.css`.
- Added `.ui-mode-emblem`, `.ui-mode-emblem--log`, `.ui-mode-rail`, `.ui-mode-banner`, `.ui-mode-tile`, and `.ui-ticket-stub` (with `.ui-ticket-stub-main` / `.ui-ticket-stub-stub` children) component classes, including per-theme emblem ink and almanac border treatments.
- Added `.ui-mode-tile-cursor` helper so the active tile cursor shows only when `aria-pressed="true"`.
- Regenerated `web/static/app.css`; `go test -short ./...` and lint pass.

## Deviations

None.

## Open issues

- `.ui-ticket-stub` notches use `background-color: var(--page)` and only punch cleanly when the stub sits directly on the page canvas; keep it out of nested `--surface` containers.
- `.ui-mode-banner` uses a 3px top border plus mode-soft fill; templates should add `data-mode="single_player|coop|versus"` on the banner/card for coloring.
- In `almanac`, `.ui-ticket-stub` uses a 2px border plus the brutalist 4px shadow; `.ui-mode-rail` width/color overrides are already scoped for it.

## Next-phase notes

- Mode emblem templates should set `data-mode="{{.Key}}"` on `.ui-mode-emblem` and put `data-mode` on `.ui-mode-rail` / `.ui-mode-banner` cards.
- Mode select tiles should set `data-mode-tile="coop|versus"` (and `data-mode` if convenient) plus `aria-pressed`; active styling is CSS-only.
- Existing `.ui-slip-card` / `.ui-card` borders are not replaced; apply `.ui-mode-rail` as a second class and let it set the left border width/color.
- Mode token values follow the design exactly and do not reuse `--positive`, `--danger`, `--warning`, or `--grade-*`.

## Commit

feat(web): add arcade mode tokens and stub CSS

Arcade mode presentation needs one shared semantic palette and ticket-stub
system across all three themes before templates can use it.
