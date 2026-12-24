---
slug: holiday-themes
status: implementing
created: "2026-12-24"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:58:03Z"
area: ui-and-notifications
complexity: medium
risk: low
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
