# Phase 1: Phase 1: Mode tokens, arcade emblems, and ticket-stub CSS

## Done

### Task 1: Add `--mode-solo-*`, `--mode-coop-*`, and `--mode-versus-*` semantic tokens across…

- Added `--mode-solo-*`, `--mode-coop-*`, and `--mode-versus-*` tokens to `paper-turf`, `redzone`, and `almanac` in `web/tailwind/input.css`.
- Added `.ui-mode-emblem`, `.ui-mode-emblem--log`, `.ui-mode-rail`, `.ui-mode-banner`, `.ui-mode-tile`, and `.ui-ticket-stub` (with `.ui-ticket-stub-main` / `.ui-ticket-stub-stub` children) component classes, including per-theme emblem ink and almanac border treatments.
- Added `.ui-mode-tile-cursor` helper so the active tile cursor shows only when `aria-pressed="true"`.
- Regenerated `web/static/app.css`; `go test -short ./...` and lint pass.

### Task 2: Add `ModePresentation` and `modePresentation(slips.DisplayMode)` in…

- Added `ModePresentation` and `modePresentation(slips.DisplayMode)` in `internal/web/modes.go` with keys, full/log codes, labels, and aria labels for all three display modes, defaulting unknown modes to Co-Op.
- Added a shared `mode-emblem` partial in `web/templates/partials.html` that renders `.ui-mode-emblem` with `data-mode-badge`, `data-mode`, `aria-label`, the visible arcade code, and an `sr-only` full mode label.
- Added `ModePresentationForTest` in a package-internal test file so the external web tests can check the mapping directly, plus `TestModePresentation` and `TestModeEmblemPartial` in `internal/web/slip_modes_test.go`.

## Deviations

### Task 2

- Registered `mode-emblem` in `partialFiles` in `internal/web/render.go` so the partial can be rendered directly through `Renderer.RenderPartial` in the unit tests.

## Open issues

### Task 1

- `.ui-ticket-stub` notches use `background-color: var(--page)` and only punch cleanly when the stub sits directly on the page canvas; keep it out of nested `--surface` containers.
- `.ui-mode-banner` uses a 3px top border plus mode-soft fill; templates should add `data-mode="single_player|coop|versus"` on the banner/card for coloring.
- In `almanac`, `.ui-ticket-stub` uses a 2px border plus the brutalist 4px shadow; `.ui-mode-rail` width/color overrides are already scoped for it.

### Task 2

- `mode-emblem` currently renders `.Code` only. The Match Log phase should either extend the partial with a log variant or add a sibling that uses `.LogCode` and `.ui-mode-emblem--log`.

## Next-phase notes

### Task 1

- Mode emblem templates should set `data-mode="{{.Key}}"` on `.ui-mode-emblem` and put `data-mode` on `.ui-mode-rail` / `.ui-mode-banner` cards.
- Mode select tiles should set `data-mode-tile="coop|versus"` (and `data-mode` if convenient) plus `aria-pressed`; active styling is CSS-only.
- Existing `.ui-slip-card` / `.ui-card` borders are not replaced; apply `.ui-mode-rail` as a second class and let it set the left border width/color.
- Mode token values follow the design exactly and do not reuse `--positive`, `--danger`, `--warning`, or `--grade-*`.

### Task 2

- Pass a `ModePresentation` value directly to `{{template "mode-emblem" .Mode}}`; the partial reads `.Key`, `.Code`, `.Label`, and `.AriaLabel`.
- `LogCode` is present on every `ModePresentation` value even though the current partial does not use it yet.

## Files touched

- `internal/web/export_modes_test.go`
- `internal/web/live_test.go`
- `internal/web/modes.go`
- `internal/web/render.go`
- `internal/web/slip_modes_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint changed: internal/web/live_test.go, test 4s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
