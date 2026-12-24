---
id: adr-holiday-themes
title: Holiday themes
type: decision
summary: Add Thanksgiving and Christmas themes that the server turns on by date for everyone, and that anyone can switch off.
area: ui-and-notifications
touched:
    - cmd/server
    - internal/auth
    - internal/config
    - internal/groups
    - internal/web
    - web
    - web/static
    - web/tailwind
    - web/templates
related:
    - config
    - local-dev
    - notifications
    - routes
    - slips
closed: "2026-12-24"
---

# Holiday themes

## Context

Football owns Thanksgiving and has moved into Christmas, but the app looks the same on both as it does in September. It
has three themes: Paper & Turf, RedZone, and 90s Almanac. Each browser gets Paper & Turf until someone taps the theme
button, and then keeps that choice for a year.

Nothing changes with the calendar. A new theme added the usual way would sit in the list until someone found it, and
anyone who had ever tapped the button would never see it on their own.

```mermaid
flowchart LR
  OPEN["Open the app"] --> SAVED{"Picked a theme before?"}
  SAVED -->|yes| THEIRS["Their theme"]
  SAVED -->|no| PAPER["Paper & Turf"]
```

## Goals and non-goals

**Why now:** It was requested, and it is a cheap way to make the biggest football days feel like an event.

**Goals:**

- Add two full themes:
  - **Thanksgiving:** warm harvest colors, like a dinner table with the game on.
  - **Christmas:** evergreen, snow, and string lights.

- Turn each one on for everyone, on Eastern time, with no deploy or switch to flip:

  | Theme | Starts | Ends |
  | ----- | ------ | ---- |
  | Thanksgiving | Monday of Thanksgiving week | The Monday after, so the whole football week is covered |
  | Christmas | December 15 | December 26 |

- Include people who already picked a theme. Their pick comes back by itself when the holiday ends.

- Let anyone switch away with the same theme button. That choice sticks on that device for the rest of the holiday, and
  the next holiday starts fresh.

- Offer a holiday theme in the theme button only while its holiday is on.

- Keep wins, losses, grades, and warnings easy to tell apart. This matters most at Christmas, when red and green are
  decoration and also mean lost and won.

- Paint the right theme on first load, with no flash of another one.

- Let a developer preview either theme on any day.

**Non-goals:**

- Other holidays, Super Bowl or team themes, and a settings page for dates.
- Snowfall, sound, or other motion.
- Changing the app icon, install splash screen, push alerts, or the wording in the app.
- Syncing theme choices across a person's devices.
- Redesigning or removing the three current themes.

## Decision

Add Thanksgiving and Christmas themes that the server turns on by date for everyone, and that anyone can switch off.

### Before

```mermaid
flowchart LR
  PICK["Saved pick"] --> THEME["Theme shown"]
  DEFAULT["Paper & Turf"] -->|"no pick"| THEME
```

### After

```mermaid
flowchart LR
  DATE["Today's date (NEW)"] --> ON{"Holiday on, and not<br/>switched off here? (NEW)"}
  ON -->|yes| HOLIDAY["Holiday theme (NEW)"]
  ON -->|no| USUAL["Saved pick, or Paper & Turf"]
```

The server already chooses the theme before it sends a page, so adding the date there avoids a flash and needs no
scheduled job. The dates are fixed rules in the app, and Thanksgiving is worked out each year.

Changing only the default would be simpler, but it would skip everyone who ever tapped the theme button, and the request
was for everyone. Overwriting saved picks would reach everyone too, but it would lose what they chose. So a holiday sits
on top of the saved pick and never replaces it.

Decorating the three current themes, say with a string of lights, would respect each person's pick. But it means six
looks to design and check instead of two, and a smaller effect.

`complexity: medium` fits because the date, the saved pick, and the switched-off choice must agree between the server
and the browser, and two palettes must work on every screen. `risk: low` fits because only looks change, the date rules
are easy to test, and anyone can switch away, though contrast needs a look on a phone.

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

- **Change only the default theme.** Simpler, but it skipped everyone who had ever tapped the theme button, and the goal
  was to reach everyone.
- **Overwrite the saved pick with the holiday.** Reached everyone, but lost the person's chosen theme. The holiday now
  layers over the saved pick instead.
- **Decorate all three existing themes.** Respected each pick, but meant designing and checking six looks instead of two
  with a smaller effect.
- **Pass a clock into every page builder.** Rejected because three packages build pages and two have no clock; one
  middleware keeps the holiday on the request.
- **Store the holiday in `pc_theme`.** Rejected because it would replace the saved pick and could outlive the holiday.
  Holidays are server-driven and `pc_theme` only accepts the three permanent themes.
- **Choose the holiday in client script.** Rejected because the server already picks the theme before sending a page, so
  doing it there avoids a flash and needs no scheduled job.

## Implementation notes

- The Christmas accent in the design (`#f2c14e` gold) was too light to read as accent text or line color on light cards,
  hiding links, labels, and focus rings. It shipped darker (`#8a5a00`) with white accent text, and the contrast test now
  checks accent text on cards so a light accent cannot return.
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
