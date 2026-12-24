# Design: Holiday themes

## Key decisions

**Approach:** One middleware works out today's holiday and puts it on the request. The existing theme lookup shows that
holiday unless this browser switched it off, and otherwise uses the saved pick. Ruled out: a clock argument at every
page builder, because three packages build pages and two of them have no clock.

**Touches:** The theme lookup, the layout, the theme button script, the stylesheet, and one dev-only setting. The three
current themes, the `pc_theme` cookie's meaning, and the install manifest stay the same.

**Done when:** On December 15 Eastern, someone whose saved theme is RedZone opens the app and sees Christmas with no
flash. One tap shows RedZone and it stays that way. Someone who never tapped is back on their own theme on December 27.

## Context

- `internal/web/theme.go` holds an allowlist and `ThemeFromRequest(r)`, which reads the `pc_theme` cookie and falls back
  to Paper & Turf. Pages store only the theme ID in `Page.Theme`, and `Page.ActiveTheme()` looks it up.
- `ThemeFromRequest` is called in `internal/web` (slips, Pick-Em, research, share), `internal/groups`, `internal/auth`,
  and `cmd/server/sandbox.go`.
- `web/static/app.js` keeps its own copy of the catalog. Tapping `[data-theme-cycle]` swaps `data-theme`, updates two
  meta tags, and writes `pc_theme` for a year. No request is sent.
- `web/tailwind/input.css` has one token block per theme, plus a few component rules per theme. `go generate ./...`
  compiles it to `web/static/app.css`.
- `web/embed_test.go` checks tokens for a hard-coded list of three themes.
- `internal/tz.Eastern` is the app's Eastern zone. The sandbox clock is fixed in early November, so no holiday is ever
  on there.

## Approach

### Choosing the theme

```mermaid
flowchart TD
  REQ["Request"] --> MW["WithHoliday middleware (NEW)<br/>clock or preview"]
  MW --> LOOK["ThemeFromRequest"]
  LOOK --> H{"Holiday on?"}
  H -->|no| SAVED["pc_theme, or Paper & Turf"]
  H -->|yes| OFF{"pc_holiday_off<br/>names this holiday?"}
  OFF -->|yes| SAVED
  OFF -->|no| SHOW["Holiday theme"]
```

- `HolidayOn(now)` is a pure function that returns the active holiday or nothing. A holiday has a theme and a key with
  its year, such as `christmas-2026`.
- `WithHoliday` wraps the whole server in `cmd/server`, so sign-in and shared slips get the theme too. Without the
  middleware there is no holiday, which keeps existing tests unchanged.
- `ThemeFromRequest` returns a `ThemeChoice`: the theme to show, the saved pick, and the active holiday if any.
  `Page.Theme` takes that type, so the compiler finds every page builder. The zero value still means Paper & Turf.
- `pc_theme` only accepts the three permanent themes. A holiday can never be saved as a pick.

| Holiday | First moment, Eastern | Ends before, Eastern |
| ------- | --------------------- | -------------------- |
| Thanksgiving | Monday 00:00 of the week with November's fourth Thursday | Tuesday 00:00 of the next week |
| Christmas | December 15, 00:00 | December 27, 00:00 |

A page left open across midnight changes on its next load.

### The theme button

The layout puts the holiday's key and theme ID, and the saved pick, on the button as data attributes. The script adds
the holiday theme to its list only when those are present.

```mermaid
stateDiagram-v2
  [*] --> Holiday: first visit in the window
  Holiday --> Saved: tap, write pc_holiday_off
  Saved --> NextTheme: tap, write pc_theme
  NextTheme --> NextTheme: tap, write pc_theme
  NextTheme --> Holiday: tap after the last theme, clear pc_holiday_off
```

- The order is Paper & Turf, RedZone, 90s Almanac, holiday, then around again.
- The first tap away from the holiday shows the saved pick and does not write `pc_theme`.
- If the person cycled into the holiday on this page, the next tap goes to Paper & Turf. Otherwise someone with Almanac
  saved would bounce between two themes forever.
- `pc_holiday_off` holds the holiday key and lasts 30 days, with the same path and security flags as `pc_theme`. A new
  year or a new holiday has a new key, so it starts fresh.

### The two looks

Both use a dark page with light cards, like Paper & Turf, so scores and odds stay easy to read. These starting colors
were checked for contrast. Text pairs measure at least 4.5 to 1.

| Token | Thanksgiving | Christmas |
| ----- | ------------ | --------- |
| Page, page text | `#3a1f12`, `#fdf3e3` | `#0f2a1d`, `#f8faf7` |
| Top and bottom bars | `#2a150c` | `#7f1d1d` |
| Card, second card | `#fdf6ea`, `#f5e8d2` | `#fbfdfb`, `#eef4f0` |
| Text, muted text | `#2b1a10`, `#6b4f3a` | `#17211b`, `#4a5a50` |
| Accent, accent text | `#b9500a`, `#ffffff` | `#f2c14e`, `#2a1c02` |

- Win, loss, warning, grade, hit chance, and slip mode colors copy Paper & Turf's values, which are tuned for light
  cards.
- Red and green are decoration only on the page background and the bars. Inside cards they keep their usual meaning. The
  Christmas accent is gold for the same reason.
- Decoration is CSS only: a still row of string lights under the Christmas header, and a stitched border under the
  Thanksgiving one. It takes no taps, adds no height, and is hidden from screen readers.

### Preview

`HOLIDAY_PREVIEW` accepts `thanksgiving` or `christmas` and turns that holiday on whatever the date. It works in dev and
in the sandbox. Production refuses to start with it set, the same way it refuses `SUNDAY_SANDBOX`.

## Verification

- `go generate ./...`, `go test ./...`, lint, and `good-vibes check` pass.
- Date tests at the minute before and after each edge, in Eastern time from UTC clocks. Cover years when November 1 is a
  Thursday and a Friday, and one server clock that is already on the next UTC day.
- Lookup tests: no cookies, each saved pick, switched off, switched off for last year's key, a holiday ID forged into
  `pc_theme`, and no middleware.
- A server test in the Christmas window loads sign-in, a shared slip, groups, a slip, Research, and Pick-Em, and checks
  `data-theme` on each.
- Every theme defines the same tokens as Paper & Turf. A test measures contrast for the text pairs in both holiday
  themes and fails below 4.5 to 1. The current hard-coded theme lists read from one shared list.
- Config tests: both values, an unknown value, and a production start with a preview set.
- By hand with the preview at 360 px, for each theme: week page, open slip, live slip, settled slip with wins and
  losses, Versus board, Record Book with charts, pick board, a dialog, and a shared image. Someone other than the author
  should tell wins from losses at a glance.
- By hand: every button path in the state diagram, with a reload after each tap.

## Risks

- **Christmas red reads as a loss.** Red stays out of cards, and results always carry a word as well as a color.
- **The Go and script catalogs drift apart.** A Go test compares IDs, labels, and colors in `app.js` with the server's
  list.
- **Other changes add theme-specific styles.** The token test covers any new token. New per-theme component rules need a
  look in the holiday preview.
- **Cookies are blocked or cleared.** The holiday shows again. One tap hides it.
- **Christmas 2026 ends December 26.** If this lands later, the first real use is Thanksgiving 2027.

## TODO

### Phase 1: Christmas

Complexity: medium (the server's date, two cookies, and the button script must agree on one state)

Risk: low (looks only, with date, lookup, and contrast tests, and one tap to switch away)

- [x] Add the holiday dates, `WithHoliday`, `ThemeChoice`, and the Christmas theme with its string lights, shown on
      every page in its window, with date, lookup, server, token, and contrast tests.
- [x] Teach the theme button to switch the holiday off and on, with `pc_holiday_off` and the catalog match test. Update
      the Themes section of `docs/reference/routes.md`.
- [x] Add `HOLIDAY_PREVIEW` with config tests, and document it in `docs/reference/config.md` and
      `docs/guides/local-dev.md`.

### Phase 2: Thanksgiving

Complexity: low (adds one date rule and one palette to the pattern from Phase 1)

Risk: low (same tests and same way out as Christmas)

- [x] Add the Thanksgiving dates and theme with date edge tests across several years, and add it to the themes table in
      `docs/reference/routes.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-6
