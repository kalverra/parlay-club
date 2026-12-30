# Task 2: Shared semantic component primitives

## Done

- Added `.ui-btn` with `--primary`, `--secondary`, `--ghost`, `--danger`, and `--sm` variants to `web/tailwind/input.css`, all driven by existing theme tokens with Almanac ink-border/shadow and RedZone tight-radius overrides and a 44px minimum height.
- Added `.ui-badge` / `.ui-badge--pill`, `.ui-chip` (active/pressed states, 44px floor), `.ui-segmented` (active accent state, 44px child targets), `.ui-disclosure-chevron` + `.ui-disclosure-body` with reduced-motion overrides, and `.ui-strip` with scroll snap, overscroll containment, hidden scrollbars, and edge-fade masking.
- Added shared `:focus-visible` outlines for buttons, chips, and segmented controls, plus active scale feedback.
- Regenerated `web/static/app.css` via `go generate ./...`.
- Added `TestSharedComponentClassesCompiled` in `web/embed_test.go` asserting source and compiled CSS classes, focus rings, disclosure/strip behavior, theme-token bindings, theme overrides, reduced motion, and theme token availability across all five themes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `.ui-badge` is ordered before the semantic `.chance-*`, `.badge-*`, and `.grade-*` rules in the components layer, so pairing them on one element (for example `ui-badge ui-badge--pill chance-2`) lets semantic colors win without overrides.
- Put `.ui-disclosure-body` on the non-summary content of `<details>` to get the fade; the existing closed-details `display: none` rule remains intact for html2canvas.
- `.ui-strip` applies a 0.5rem edge-fade mask from the first pixel; add horizontal padding if first/last items need full opacity at the edges.
- `.ui-segmented` items and `.ui-btn--sm` both keep the 44px minimum height, while segmented controls still use compact 12px text.

## Commit

feat(web): add shared semantic UI primitives

Screens had drifted into mismatched buttons, badges, filter chips, and disclosure chevrons. One token-driven primitive layer gives every view the same control grammar before templates migrate onto it.
