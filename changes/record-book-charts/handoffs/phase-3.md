# Phase 3: Phase 3: Touch-and-hover SVG inspection and documentation

## Done

### Task 5: Add delegated `[data-record-chart]` tap/focus/hover popover handling in…

- Added one delegated `[data-record-chart]` point inspector in `web/static/app.js` (before the client-timing block) supporting tap/click pinning, `Enter`/`Space` keyboard toggle, `focusin`/`focusout`, fine-pointer `pointerenter`/`pointerleave` preview, outside click and `Escape` dismissal, `htmx:beforeSwap` cleanup, and `resize` repositioning.
- Popover renders `data-title`, `data-subtitle`, and a safe same-origin (`/...`) `View →` link using DOM nodes (`textContent`), clamped inside the chart card bounds for 375 px phone and desktop widths.
- Added responsive SVG sizing, `.is-active` / `:focus-visible` halo ring styles using semantic `--accent` tokens, popover wrapping, and `prefers-reduced-motion` handling in `web/tailwind/input.css`, then regenerated `web/static/app.css` via `good-vibes verify generate`.
- Added `TestAppJSAndCSSSupportRecordChartInspection` in `internal/web/static_test.go`.

### Task 6: Update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and…

- Added the `internal/record/charts.go` node to the Record Book overview diagram in `docs/concepts/record-book.md`.
- Added a `Season charts and point inspection` section covering all eight Co-Op, Versus, Pick-Em, and member detail SVG charts.
- Documented each chart's independent `2+` qualifying-point threshold, replay-grade fallback behavior, and delegated touch/hover/keyboard popover inspection.
- Trimmed wording and inline code spans so `good-vibes docs lint` passes with 0 errors under the concept doc line and span budgets.

## Deviations

### Task 5

Placed the record chart inspector before the client-timing block in `web/static/app.js` instead of appending at EOF so `TestAppJSKeepsClientTimingsFreeOfUserData` stays isolated and green.

## Open issues

### Task 5

- Follow-up: `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` (`internal/web/research_test.go:3758`) returned 404 intermittently during verify gate runs. It passed on reruns (`-count=3`, `-race -count=20`, and `good-vibes verify test`) and is unrelated to Record Book chart JS/CSS.

## Next-phase notes

### Task 5

Task 6 can update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and member detail SVG charts, their `>= 2` point display thresholds, and tap/focus/hover point inspection.

### Task 6

All tasks in `changes/record-book-charts/design.md` are complete; ready for final gate and close-out.

## Files touched

- `docs/concepts/record-book.md`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/record-book.md, betterleaks 100ms; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
