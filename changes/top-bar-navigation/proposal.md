---
slug: top-bar-navigation
status: implementing
created: "2026-12-24"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:58:03Z"
area: ui-and-notifications
complexity: low
risk: medium
---

# Top bar navigation

## Context

The top left corner of every screen should tell you where you are and get you somewhere else. It fails at both.

**The group menu bounces you back.** Picking a group saves your choice and reloads the page you are on. But a slip page
and a group's week page each belong to one group, and opening one makes that group active again. So if you are on the
Lake House page and pick Sunday Club, the page reloads and you are still in Lake House. Those are the screens where
people spend most of their time. On screens that do not depend on the group, the page reloads and only the name changes.

```mermaid
flowchart LR
  PICK["On a Lake House slip,<br/>pick Sunday Club"] --> SAVE["Sunday Club saved"]
  SAVE --> RELOAD["Reload the same slip"]
  RELOAD --> RESET["Slip sets Lake House again"]
  RESET -->|"nothing changed"| PICK
```

If you have one group, its name is a link to group settings, not to the group.

**There is no steady way back.** The installed app has no browser back button. Some inner screens have a small back link
in the page, each with its own words and place. A slip page, the screen people open most from Live and the Record Book,
has none. The links that exist go to a fixed screen, not always the one you came from.

## Goals and non-goals

**Why now:** People reported both. Push alerts are about to be turned on, and an alert drops you straight onto a slip
with no way back in the app.

**Goals:**

- Picking a group always lands you in that group. From the Record Book or Pick-Em, you stay on that screen and see the
  new group's version. From anywhere else, you land on the group's week page, where its slips are.
- With one group, tapping its name opens that group too.
- Every inner screen has a back arrow in the same spot.
- Back returns to the last screen you were on in the app. If there is none, as with an alert or a shared link, it goes
  up to the natural parent, such as a slip's group.
- Back never leaves the app, reopens sign-in, or repeats something you submitted.
- The top bar still fits a phone with a long group name.

**Non-goals:**

- A hamburger menu, or any change to the bottom tabs.
- Listing slips in the group menu.
- Changing what makes a group active when you open its slip or week page.
- Remembering scroll position or unsaved filters beyond what the browser already does.
- Navigation on public shared slips and signed-out pages.

## Decision

Make the top left corner do two things on every screen: go back, and open the group you pick.

### Before

```mermaid
flowchart LR
  HOME["Home button"] --> LIST["Group list"]
  MENU["Group menu"] --> SAME["Reloads the same page"]
  LINK["Back links on some screens"] --> FIXED["A fixed screen"]
```

### After

```mermaid
flowchart LR
  BACK["Back arrow on inner screens (NEW)<br/>Home button on main screens"] --> PREV["Last screen, or its parent (NEW)"]
  MENU["Group menu"] --> PICKED["The group you picked (CHANGED)"]
```

The back arrow takes the home button's place on inner screens, so the bar gets no wider. Home stays one tap away on the
Groups tab. The scattered back links go away, so there is one back control per screen.

A hamburger menu is not worth it. The six main screens already sit in the bottom bar, one tap away and always visible. A
hamburger would hide them behind a second tap, and it would not fix either problem: a group picked from a hamburger
would bounce back the same way.

Using only the browser's history for back is simpler, but it does nothing when an alert opened the screen. Using only
fixed parents always works, but it sends someone who came from Live to the wrong place. So we use history first and the
parent as the fallback.

`complexity: low` fits because the group menu fix and the arrow each follow patterns the app already has, with one small
rule for choosing where back goes. `risk: medium` fits because the bar is on every screen and history in an installed
phone app needs a check by hand, but no saved data changes.
