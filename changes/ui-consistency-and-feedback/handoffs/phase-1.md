# Phase 1: Phase 1: Fix contrast leaks and add shared visual primitives

## Done

### Task 1: Fix dark-on-dark page-canvas contrast bugs (`text-ink`/`text-ink-muted` on `bg-page`)…

- Switched page-canvas text in `pickem.html`, `recap.html` (including `#recap-share-card`), `research_bet.html` section headings, and `live-panel` in `partials.html` from `text-ink`/`text-ink-muted`/`text-ink-subtle` to `text-page-ink`/`text-page-muted`.
- Replaced ad-hoc card wrappers in `pickem.html` (`pickem-to-slip` banner), `pick-boost-bar`, and `pick-detail-empty` with `.ui-card`.
- Added `internal/web/contrast_test.go` with rendered HTML tests asserting page ink classes on the four views and `.ui-card` usage on the three wrappers.
- Regenerated CSS with `go generate ./...`; `go test -short ./...` passes.

### Task 2: Add shared semantic component classes (`.ui-btn` variants, `.ui-badge` /…

- Added `.ui-btn` with `--primary`, `--secondary`, `--ghost`, `--danger`, and `--sm` variants to `web/tailwind/input.css`, all driven by existing theme tokens with Almanac ink-border/shadow and RedZone tight-radius overrides and a 44px minimum height.
- Added `.ui-badge` / `.ui-badge--pill`, `.ui-chip` (active/pressed states, 44px floor), `.ui-segmented` (active accent state, 44px child targets), `.ui-disclosure-chevron` + `.ui-disclosure-body` with reduced-motion overrides, and `.ui-strip` with scroll snap, overscroll containment, hidden scrollbars, and edge-fade masking.
- Added shared `:focus-visible` outlines for buttons, chips, and segmented controls, plus active scale feedback.
- Regenerated `web/static/app.css` via `go generate ./...`.
- Added `TestSharedComponentClassesCompiled` in `web/embed_test.go` asserting source and compiled CSS classes, focus rings, disclosure/strip behavior, theme-token bindings, theme overrides, reduced motion, and theme token availability across all five themes.

### Phase review fix

- Moved the `prefers-reduced-motion` block after the HTMX tap rules and added `a[hx-get]` / `button[hx-*]` selectors so reduced motion disables their transition and active transform.
- Wired `syncStripOverflow` into `htmx:oobAfterSwap`, `htmx:afterSettle`, and a capture-phase `toggle` listener for `<details>`, and skipped zero-width strips so hidden strips are not marked early.
- Added `TestAppJSSyncsOverflowingStrips` to pin the load, swap, out-of-band swap, and disclosure paths plus setting and clearing `data-strip-scrollable`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `pick-detail-empty` now uses `ui-card border-dashed p-4 text-sm text-ink-muted` instead of the prior chrome-tinted placeholder; later phases should preserve the `.ui-card` wrapper when restyling.
- `pick-boost-bar` inner panel now uses `.ui-card mt-2 space-y-3 p-3 shadow-sm`; the boost summary chip remains a filter chip until the shared `.ui-chip` task.
- Existing `text-page-ink`/`text-page-muted` utilities were already compiled in `web/static/app.css`, so regeneration produced no CSS diff for this task.

### Task 2

- `.ui-badge` is ordered before the semantic `.chance-*`, `.badge-*`, and `.grade-*` rules in the components layer, so pairing them on one element (for example `ui-badge ui-badge--pill chance-2`) lets semantic colors win without overrides.
- Put `.ui-disclosure-body` on the non-summary content of `<details>` to get the fade; the existing closed-details `display: none` rule remains intact for html2canvas.
- `.ui-strip` applies a 0.5rem edge-fade mask from the first pixel; add horizontal padding if first/last items need full opacity at the edges.
- `.ui-segmented` items and `.ui-btn--sm` both keep the 44px minimum height, while segmented controls still use compact 12px text.

### Phase review fix

Strips rendered by out-of-band swaps or revealed inside disclosures now get re-measured automatically. Reduced-motion overrides cover HTMX-tagged controls as well as `.ui-btn` and `.ui-chip`.

## Files touched

- `internal/web/contrast_test.go`
- `internal/web/static_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`
- `web/templates/pickem.html`
- `web/templates/recap.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint 1.7s, test 6.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
