## Done

- Added `ModePresentation` and `modePresentation(slips.DisplayMode)` in `internal/web/modes.go` with keys, full/log codes, labels, and aria labels for all three display modes, defaulting unknown modes to Co-Op.
- Added a shared `mode-emblem` partial in `web/templates/partials.html` that renders `.ui-mode-emblem` with `data-mode-badge`, `data-mode`, `aria-label`, the visible arcade code, and an `sr-only` full mode label.
- Added `ModePresentationForTest` in a package-internal test file so the external web tests can check the mapping directly, plus `TestModePresentation` and `TestModeEmblemPartial` in `internal/web/slip_modes_test.go`.

## Deviations

- Registered `mode-emblem` in `partialFiles` in `internal/web/render.go` so the partial can be rendered directly through `Renderer.RenderPartial` in the unit tests.

## Open issues

- `mode-emblem` currently renders `.Code` only. The Match Log phase should either extend the partial with a log variant or add a sibling that uses `.LogCode` and `.ui-mode-emblem--log`.

## Next-phase notes

- Pass a `ModePresentation` value directly to `{{template "mode-emblem" .Mode}}`; the partial reads `.Key`, `.Code`, `.Label`, and `.AriaLabel`.
- `LogCode` is present on every `ModePresentation` value even though the current partial does not use it yet.

## Commit

feat(web): add arcade mode presentation

Templates need one shared source for arcade mode codes, labels, and accessible names before the home, slip, live, and history screens can use them.
