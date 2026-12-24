---
slug: holiday-themes
run: 20261224-160427-holiday-themes
outcome: done
generated: 2026-12-24T16:21:38Z
---

# Run summary: holiday-themes

## Outcome

- Status: done
- Branch: holiday-themes
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-6 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-6 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 15m27s
- Cost: $1.70
- Fresh input tokens: 930801
- Cache read tokens: 20291562
- Cache write tokens: 230923
- Output tokens: 162586

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 2827770 | $1.43 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 18788102 | $0.28 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 9m9s | 59% |
| Worker commands | 1m41s | 11% |
| Worker other | 51s | 6% |
| Gate checks | 17s | 2% |
| Review | 2m13s | 14% |
| Other | 1m15s | 8% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test` | other | 6 | 41s |
| `good-vibes verify lint` | other | 3 | 17s |
| `gofmt -w internal/config/config.go && good-vibes verify lint && good-vibes verify test` | lint | 1 | 10s |
| `go test -short ./...` | test | 1 | 9s |
| `gofmt -w internal/web/theme_unit_test.go internal/web/layout_test.go && good-vibes verify lint` | lint | 1 | 5s |

Duplicate work:

- `go test -short ./...`: 1 run, 9s; the gate ran `test` 1 time, 6s.
## Phases

### Phase 1: Christmas

Tasks:

- [x] Add the holiday dates, `WithHoliday`, `ThemeChoice`, and the Christmas theme with its string lights, shown on every page in its window, with date, lookup, server, token, and contrast tests.
- [x] Teach the theme button to switch the holiday off and on, with `pc_holiday_off` and the catalog match test. Update the Themes section of `docs/reference/routes.md`.
- [x] Add `HOLIDAY_PREVIEW` with config tests, and document it in `docs/reference/config.md` and `docs/guides/local-dev.md`.

Phase totals: 3 checkpoints, 8m21s, $0.15, 9766325 input / 89373 output / 9321414 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add the holiday dates, `WithHoliday`, `ThemeChoice`, and the Christmas theme with its…

- Added `HolidayOn` for the December 15–26 Eastern Christmas window with `christmas-YYYY` keys, `WithHoliday` request middleware, and the `ThemeChoice` lookup result carrying the shown theme, saved pick, and active holiday.
- `ThemeFromRequest` now shows the holiday unless `pc_holiday_off` names its key, keeps `pc_theme` limited to the three permanent themes, and wraps the whole server in `cmd/server` so sign-in and shared slips get the holiday too.
- Added the Christmas theme tokens, Christmas theme metadata, and the CSS-only string-light row under the header, with all semantic win/loss/grade/chance/mode tokens copied from Paper & Turf.
- Added date boundary tests, lookup and forged-cookie tests, a server test across sign-in/shared slip/groups/slip/Research/Pick-Em, shared token-parity tests, contrast tests, and a string-lights CSS test; regenerated `web/static/app.css`.

### Task 2: Teach the theme button to switch the holiday off and on, with `pc_holiday_off` and the…

- The header theme button now carries `data-theme-saved`, `data-holiday-key`, and `data-holiday-theme`, so `app.js` can add the active holiday to its cycling catalog only when the layout reports one.
- `app.js` handles the off/on cycle: the first tap away from a holiday shows the saved pick and writes `pc_holiday_off` for 30 days without touching `pc_theme`; cycling past 90s Almanac enters the holiday and clears `pc_holiday_off`; a cycled-in holiday moves to Paper & Turf on the next tap instead of bouncing back to Almanac.
- Cookie writing moved out of `applyTheme` into the cycle logic so holiday themes never land in `pc_theme`, while permanent picks keep the one-year cookie and same path/Secure flags.
- Added a Go catalog match test comparing `themeCatalog` and `holidayThemeCatalog` in `app.js` against the server allowlist (IDs, labels, short labels, color schemes, and theme colors), plus a layout test for the holiday data attributes.
- Updated the Themes section of `docs/reference/routes.md` with the holiday row, `pc_holiday_off`, the button data attributes, and the cycling/cookie rules.

### Task 3: Add `HOLIDAY_PREVIEW` with config tests, and document it in `docs/reference/config.md`…

- Added `HOLIDAY_PREVIEW` to `internal/config`, accepting `thanksgiving` or `christmas` after trimming whitespace, rejecting unknown values, and rejecting any value in prod.
- Added `WithHolidayPreview(now, preview)` in `internal/web`, with `WithHoliday(now)` delegating to it; a valid holiday preview forces that holiday keyed to the current Eastern year on every request, while empty or unknown previews fall back to the calendar window.
- Wired `cmd/server` to call `WithHolidayPreview(appNow, cfg.HolidayPreview)`, so previews work in dev and sandbox and the sandbox scenario clock supplies the year.
- Added config tests for both values in dev and sandbox, unknown values, and prod rejection, plus web middleware tests for forced preview, empty/unknown fallback, and ignoring permanent theme names.
- Documented `HOLIDAY_PREVIEW` in `docs/reference/config.md` (variable table, behavior, rejected values) and `docs/guides/local-dev.md` (dev and sandbox commands plus how to dismiss and restore the preview).

### Phase 2: Thanksgiving

Tasks:

- [x] Add the Thanksgiving dates and theme with date edge tests across several years, and add it to the themes table in `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 6m30s, $1.51, 9032060 input / 64363 output / 8521738 cache read / 230923 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add the Thanksgiving dates and theme with date edge tests across several years, and add…

- Added the `thanksgiving` theme with its palette, semantic tokens copied from Paper & Turf, and a still stitched border under the header.
- Added the Thanksgiving date window to `HolidayOn`, covering Monday 00:00 of the week with November's fourth Thursday through Tuesday 00:00 of the next week Eastern, keyed `thanksgiving-YYYY`.
- Registered the holiday in the browser's `holidayThemeCatalog` and added it to the shared token and contrast test lists.
- Added date edge tests for 2024 (November 1 Friday), 2026 (November 1 Sunday), and 2029 (November 1 Thursday), including next-UTC-day server clocks, plus preview, layout, and stitched-border tests and the themes table row in `docs/reference/routes.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
