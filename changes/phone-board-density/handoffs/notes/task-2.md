## Done

- Trimmed the site header to `h-12 sm:h-14` and the main content container to `px-2.5 pt-2.5 sm:px-4 sm:pt-4` in `web/templates/layout.html`, keeping the `h-11` header controls and fixed dock/tab-bar clearance intact.
- Updated `web/templates/sandbox_phone.html` to default to the Pixel 8/9 `412 × 915` viewport, added the `360 × 800` compact floor preset, and bumped the stored-size key to `pc_sandbox_phone_size_v3`.
- Added `TestLayoutUsesPhoneCompactShell` in `internal/web/layout_test.go` and updated the sandbox phone endpoint assertions in `cmd/server/sandbox_test.go` for the new default and presets.
- Updated the sandbox phone viewport references in `docs/guides/local-dev.md`, `docs/reference/routes.md`, `docs/reference/sandbox-replay.md`, and `docs/reference/prod-clone.md`.

## Deviations

- None.

## Open issues

- `web/templates/pick.html` still offsets its sticky chrome with `top-14`; that switch to `top-12 sm:top-14` belongs to the Phase 2 pick-detail task.
- The header stays 48px on phones while controls are 44px tall, leaving 2px above and below inside the border box; verify Almanac's 2px border treatment during the phone audit.

## Next-phase notes

- Pick detail's sticky header and tabs must account for the 48px phone app header (`top-12 sm:top-14`).
- `sandbox_phone.html` still sets its `:root` default variables and JS fallback dimensions to 412 × 915; keep those in sync if the reference viewport ever changes.

## Commit

feat(ui): tighten phone shell and sandbox default

Give every screen 14px more vertical room and 12px more horizontal width before content starts, and make the local phone preview default to the Pixel 8 reference viewport with a 360px floor preset.
