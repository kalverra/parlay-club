# Phase 1: Phase 1: Phone-first shell, shared density primitives, and sandbox presets

## Done

### Task 1: Add phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`…

- Added phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`, `--card-pad-y`, `--stack-gap`) on a separate `:root` rule before `@layer components`, widening at `640px`, so the existing navigation geometry `:root` rule stays byte-for-byte intact.
- Added shared `@layer components` primitives `.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-identity-wrap`, compact `.ui-chip--compact`, and compact `.ui-segmented` items with expanded `::after` hit areas.
- Added `.ui-strip:has(.ui-chip--compact)` padding/margin compensation so scrolling strips do not clip expanded hit boxes.
- Regenerated `web/static/app.css` and added `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` guarding tokens, primitives, primitive/semantic ordering, and layer order.

### Task 2: Tighten `web/templates/layout.html` for phones (`h-12 sm:h-14` header…

- Trimmed the site header to `h-12 sm:h-14` and the main content container to `px-2.5 pt-2.5 sm:px-4 sm:pt-4` in `web/templates/layout.html`, keeping the `h-11` header controls and fixed dock/tab-bar clearance intact.
- Updated `web/templates/sandbox_phone.html` to default to the Pixel 8/9 `412 × 915` viewport, added the `360 × 800` compact floor preset, and bumped the stored-size key to `pc_sandbox_phone_size_v3`.
- Added `TestLayoutUsesPhoneCompactShell` in `internal/web/layout_test.go` and updated the sandbox phone endpoint assertions in `cmd/server/sandbox_test.go` for the new default and presets.
- Updated the sandbox phone viewport references in `docs/guides/local-dev.md`, `docs/reference/routes.md`, `docs/reference/sandbox-replay.md`, and `docs/reference/prod-clone.md`.

## Deviations

### Task 1

- Expanded hit-area pseudo-elements use `inset: -0.5rem 0` rather than the design's example `-0.375rem 0`. On a `32px` visual control, `-0.375rem` yields only `40–42px` once the `1–2px` theme borders are excluded from the padding box, below the `44px` floor in Almanac; `-0.5rem` yields `44px` in Almanac and `46–48px` elsewhere.

### Task 2

- None.

## Open issues

### Task 1

- `.ui-chip--compact` and `.ui-segmented` now have smaller default visual heights globally; templates that rely on compact sizing should adopt the chip modifier/strip compensation deliberately in later phases.
- The expanded `::after` hit areas extend about `5px` outside a segmented control's border; verify spacing when placing controls directly beside other rows.

### Task 2

- `web/templates/pick.html` still offsets its sticky chrome with `top-14`; that switch to `top-12 sm:top-14` belongs to the Phase 2 pick-detail task.
- The header stays 48px on phones while controls are 44px tall, leaving 2px above and below inside the border box; verify Almanac's 2px border treatment during the phone audit.

## Next-phase notes

### Task 1

- `layout.html` and `sandbox_phone.html` still use the old shell geometry and `393 × 852` default; that belongs to Task 2.
- Later screen sweeps can apply `.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-chip--compact`, and `.ui-identity-wrap` directly; compact `.ui-segmented` is already the base style.
- When adding `.ui-chip--compact` to a `.ui-strip`, the strip compensation rule activates automatically via `:has`.

### Task 2

- Pick detail's sticky header and tabs must account for the 48px phone app header (`top-12 sm:top-14`).
- `sandbox_phone.html` still sets its `:root` default variables and JS fallback dimensions to 412 × 915; keep those in sync if the reference viewport ever changes.

## Files touched

- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/guides/local-dev.md`
- `docs/reference/prod-clone.md`
- `docs/reference/routes.md`
- `docs/reference/sandbox-replay.md`
- `internal/web/layout_test.go`
- `internal/web/template_components_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/layout.html`
- `web/templates/sandbox_phone.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/reference/sandbox-replay.md, generate 400ms, mod 0s, lint 4.6s, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
