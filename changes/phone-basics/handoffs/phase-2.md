# Phase 2: Phase 2: Serve the fonts

## Done

### Task 3: Add the font files, licenses, and font rules, remove the Google links, and test both…

- Added the six Latin `.woff2` font files (82,232 bytes total) with versioned filenames directly in `web/static/`: Barlow Condensed 600 and 700 (`v13`), IBM Plex Mono 400, 500, and 600 (`v23`), and Space Grotesk 500–700 (`v22`).
- Added the three OFL license files beside the fonts (`barlow-condensed-OFL.txt`, `ibm-plex-mono-OFL.txt`, `space-grotesk-OFL.txt`).
- Declared all six `@font-face` rules with `font-display: swap` and the Latin `unicode-range` in `web/tailwind/input.css`, regenerated `web/static/app.css` via `good-vibes verify generate`, and removed the three Google Fonts `<link>` tags from `web/templates/layout.html`.
- Added `TestStaticHostsFontsUnder100KB` and `TestTemplatesDoNotReferenceGoogleFonts` in `internal/web/static_test.go`.
- Documented the self-hosted font files and licenses under Themes in `docs/reference/routes.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

Phase 3 strips leading indentation when templates load, then limits Research to 20 cards at a time and players with lines this week (plus the selected player) with a 150 KB cap test. No font or Google Fonts references remain in `web/templates/` or `web/static/app.css`.

## Files touched

- `docs/reference/routes.md`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/barlow-condensed-OFL.txt`
- `web/static/barlow-condensed-v13-latin-600.woff2`
- `web/static/barlow-condensed-v13-latin-700.woff2`
- `web/static/ibm-plex-mono-OFL.txt`
- `web/static/ibm-plex-mono-v23-latin-400.woff2`
- `web/static/ibm-plex-mono-v23-latin-500.woff2`
- `web/static/ibm-plex-mono-v23-latin-600.woff2`
- `web/static/space-grotesk-OFL.txt`
- `web/static/space-grotesk-v22-latin-500-700.woff2`
- `web/tailwind/input.css`
- `web/templates/layout.html`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint 4.3s, test 6.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
