## Done

- Added one delegated `[data-record-chart]` point inspector in `web/static/app.js` (before the client-timing block) supporting tap/click pinning, `Enter`/`Space` keyboard toggle, `focusin`/`focusout`, fine-pointer `pointerenter`/`pointerleave` preview, outside click and `Escape` dismissal, `htmx:beforeSwap` cleanup, and `resize` repositioning.
- Popover renders `data-title`, `data-subtitle`, and a safe same-origin (`/...`) `View →` link using DOM nodes (`textContent`), clamped inside the chart card bounds for 375 px phone and desktop widths.
- Added responsive SVG sizing, `.is-active` / `:focus-visible` halo ring styles using semantic `--accent` tokens, popover wrapping, and `prefers-reduced-motion` handling in `web/tailwind/input.css`, then regenerated `web/static/app.css` via `good-vibes verify generate`.
- Added `TestAppJSAndCSSSupportRecordChartInspection` in `internal/web/static_test.go`.

## Deviations

Placed the record chart inspector before the client-timing block in `web/static/app.js` instead of appending at EOF so `TestAppJSKeepsClientTimingsFreeOfUserData` stays isolated and green.

## Open issues

- Follow-up: `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` (`internal/web/research_test.go:3758`) returned 404 intermittently during verify gate runs. It passed on reruns (`-count=3`, `-race -count=20`, and `good-vibes verify test`) and is unrelated to Record Book chart JS/CSS.

## Next-phase notes

Task 6 can update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and member detail SVG charts, their `>= 2` point display thresholds, and tap/focus/hover point inspection.

## Commit

feat(record): add touch and hover SVG chart inspector

Adds one delegated point-inspection popover handler in app.js and responsive SVG focus/halo styling in app.css so every Record Book chart point inspects cleanly on 375 px phones and desktop widths without per-chart init hooks.
