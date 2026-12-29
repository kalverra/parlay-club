## Done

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

Phase 3 strips leading indentation when templates load, then limits Research to 20 cards at a time and players with lines this week (plus the selected player) with a 150 KB cap test. No font or Google Fonts references remain in `web/templates/` or `web/static/app.css`.

## Commit

feat(web): serve Latin web fonts locally

Self-hosting the six Latin woff2 files (80.3 KiB) with versioned filenames removes external requests to Google Fonts so pages render faster and stay consistent on weak phone signal.
