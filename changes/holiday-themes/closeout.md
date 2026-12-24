# Close-out

## Overview

### Before

```mermaid
flowchart LR
  PICK["Saved pc_theme pick"] --> THEME["Theme shown on every page"]
  DEFAULT["Paper & Turf"] -->|"no pick"| THEME
```

### After

```mermaid
flowchart LR
  DATE["Today's Eastern date"] --> ON{"Holiday on, and<br/>not switched off here?"}
  ON -->|yes| HOLIDAY["Thanksgiving or Christmas theme"]
  ON -->|no| USUAL["Saved pc_theme pick, or Paper & Turf"]
  HOLIDAY --> BUTTON["Theme button writes pc_holiday_off<br/>and leaves pc_theme unchanged"]
  BUTTON --> USUAL
```

## Consequences

- **Easier:** Every page, including sign-in and shared slips, picks up a holiday through one server middleware and the
  `ThemeChoice` value, so page builders do not need a clock.
- **Easier:** A browser can dismiss a holiday in one tap and get its saved pick back, and the saved pick survives the
  season untouched.
- **Easier:** Developers can check either holiday out of season with `HOLIDAY_PREVIEW`, in dev or the sandbox, without
  changing the clock.
- **Harder:** Adding another holiday now touches the Go allowlist and date rules, CSS tokens, the browser catalog, the
  shared token and contrast test lists, and the routes docs.
- **Harder:** New per-theme component rules are not caught by the token parity or contrast tests, so they still need a
  look in the holiday preview.
- **Revisit:** Whether future holidays should decorate the existing themes instead of shipping full palettes. Full
  themes were cheaper to design and check here, but each new one repeats the multi-file registration.
- **Revisit:** The hand verification that someone other than the author can tell wins from losses at phone width. The
  tests cover contrast but not the full visual read.

## Alternatives considered

- **Change only the default theme.** Simpler, but it skipped everyone who had ever tapped the theme button, and the
  goal was to reach everyone.
- **Overwrite the saved pick with the holiday.** Reached everyone, but lost the person's chosen theme. The holiday now
  layers over the saved pick instead.
- **Decorate all three existing themes.** Respected each pick, but meant designing and checking six looks instead of
  two with a smaller effect.
- **Pass a clock into every page builder.** Rejected because three packages build pages and two have no clock; one
  middleware keeps the holiday on the request.
- **Store the holiday in `pc_theme`.** Rejected because it would replace the saved pick and could outlive the holiday.
  Holidays are server-driven and `pc_theme` only accepts the three permanent themes.
- **Choose the holiday in client script.** Rejected because the server already picks the theme before sending a page,
  so doing it there avoids a flash and needs no scheduled job.

## Implementation notes

- The Christmas accent in the design (`#f2c14e` gold) was too light to read as accent text or line color on light
  cards, hiding links, labels, and focus rings. It shipped darker (`#8a5a00`) with white accent text, and the contrast
  test now checks accent text on cards so a light accent cannot return.
- Unspecified neutral tokens for both holiday themes were chosen from the given palettes to pass 4.5:1 contrast.
  `ThemeColor` uses the bar color; semantic win, loss, warning, grade, chance, and mode tokens copy Paper & Turf so red
  and green stay decoration on the page background and bars.
- Thanksgiving runs from Monday 00:00 of Thanksgiving week through Tuesday 00:00 the next week Eastern, so the window
  includes the Monday after Thanksgiving. Christmas runs December 15 00:00 through December 27 00:00 Eastern.
- A page left open across a window boundary changes on its next load; there is no live swap at midnight.
- If a browser blocks or clears cookies, the holiday shows again and one tap hides it.
- `HOLIDAY_PREVIEW` accepts only `thanksgiving` or `christmas` (trimmed), works with the sandbox scenario clock's
  Eastern year, and stops the server from starting in prod.

## Follow-ups

- Propose shared phone-width visual snapshots for each theme's main screens (open slip, settled slip with wins and
  losses, Versus board, Record Book, dialog), covering the holiday palettes the same way the preview is checked by hand.
- Propose a single holiday registry (date rule, key, palette, and catalog metadata) if a third holiday is added, so Go,
  CSS, and the browser script cannot drift apart across the extra files.
- Propose a per-theme component-rule check or documented preview checklist when adding theme-specific styles, since
  token parity and contrast tests cover tokens but not component rules.
