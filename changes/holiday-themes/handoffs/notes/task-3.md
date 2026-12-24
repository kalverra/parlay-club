# Task 3: Holiday preview setting, config tests, and docs

## Done

- Added `HOLIDAY_PREVIEW` to `internal/config`, accepting `thanksgiving` or `christmas` after trimming whitespace, rejecting unknown values, and rejecting any value in prod.
- Added `WithHolidayPreview(now, preview)` in `internal/web`, with `WithHoliday(now)` delegating to it; a valid holiday preview forces that holiday keyed to the current Eastern year on every request, while empty or unknown previews fall back to the calendar window.
- Wired `cmd/server` to call `WithHolidayPreview(appNow, cfg.HolidayPreview)`, so previews work in dev and sandbox and the sandbox scenario clock supplies the year.
- Added config tests for both values in dev and sandbox, unknown values, and prod rejection, plus web middleware tests for forced preview, empty/unknown fallback, and ignoring permanent theme names.
- Documented `HOLIDAY_PREVIEW` in `docs/reference/config.md` (variable table, behavior, rejected values) and `docs/guides/local-dev.md` (dev and sandbox commands plus how to dismiss and restore the preview).

## Deviations

None.

## Open issues

- `HOLIDAY_PREVIEW=thanksgiving` is accepted by config now as the design specifies, but until Phase 2 adds the Thanksgiving theme to the allowlist, the preview middleware ignores it and falls back to the calendar. It starts working once Phase 2 registers the theme.

## Next-phase notes

- Phase 2: add the Thanksgiving theme to `allowedThemes` and `HolidayOn`; `previewHoliday` already derives the key (`thanksgiving-YYYY`) and theme ID (`thanksgiving`) generically, so no preview code changes are needed.
- `HOLIDAY_PREVIEW` works with `SUNDAY_SANDBOX=1`; the previewed holiday uses the sandbox scenario clock's Eastern year for its key.

## Commit

feat(theme): add holiday preview switch

Give testers a way to check holiday themes outside their date windows without changing the clock. Preview stays a dev and sandbox switch and is refused in production so an out-of-season theme cannot reach users.
