---
id: adr-top-bar-navigation
title: Top bar navigation
type: decision
summary: 'Make the top left corner do two things on every screen: go back, and open the group you pick.'
area: ui-and-notifications
touched:
    - cmd/server
    - internal/groups
    - internal/web
    - web/static
    - web/templates
related:
    - docs-hub
    - groups
    - record-book
    - routes
    - slips
closed: "2026-12-24"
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

## Overview

The top bar now knows where you are going. Picking a group redirects to a screen owned by that group, and every inner
screen gets one back arrow that returns to the last screen you were on or falls back to the screen's parent.

### Before

```mermaid
flowchart LR
  PICK["Group menu pick on a<br/>group-owned screen"] --> REFRESH["HX-Refresh: reload same URL"]
  REFRESH --> RESET["Screen sets its own group active again"]
  RESET --> STUCK["Stuck in the old group"]
  BACKLINKS["Scattered page-level back links"] --> FIXED["A fixed screen per template"]
  SLIP["Slip page"] --> NONE["No back control at all"]
```

### After

```mermaid
flowchart LR
  PICK["Group menu pick<br/>(HX-Current-URL path)"] --> LAND["Allowlisted landing table<br/>record / pickem / group week"]
  LAND --> PICKED["Lands in the picked group,<br/>which stays active"]
  ARROW["Back arrow in the header"] --> TRAIL{"Previous screen<br/>in pc_trail?"}
  TRAIL -->|yes| PREV["Last screen, with its filters"]
  TRAIL -->|no| PARENT["Server parent link<br/>(e.g. the slip's group week)"]
```

## Consequences

- Easier: switching groups from a slip or week page lands in the picked group instead of bouncing back to the old one.
- Easier: one consistent back arrow on every inner screen, including slip pages opened from alerts or pushes.
- Easier: back restores the pick board or Research with the filters last used, and falls back to the natural parent when
  no trail exists.
- Easier: a new signed-in full-page route cannot ship without a parent, because the route table test fails.
- Harder: `app.js` now owns a small trail state machine (`pc_trail`) that must stay in sync with header markup and
  `data-trail-skip` markers.
- Harder: every new inner route must be added to the route table and `nonPageGETRoutes` in
  `cmd/server/navigation_test.go`.
- Revisit: the by-hand phone checks at 360 px across themes and in the installed iPhone and Android apps are still
  open.
- Revisit: the trail can point at a slip another person deleted, which shows a 404 until the next main screen resets
  the trail.
- Revisit: `docs/reference/routes.md` now carries the parent table and trail contract, so future route changes update
  that reference too.

## Alternatives considered

- **Hamburger menu.** Rejected: the six main screens already sit in the bottom bar, so a hamburger adds a tap and would
  not fix the group-switch bounce.
- **`history.back()` only.** Rejected: it does nothing when an alert opens a screen cold, and pick-board filters push
  history entries, so Back would undo filters one at a time.
- **Fixed parents only.** Rejected: it always works but sends someone who came from Live back to the wrong screen.
- **Echoing `HX-Current-URL` in the redirect.** Rejected: replaying an arbitrary header risks open redirects and keeps
  group-owned screens bouncing. The handler builds targets only from an allowlist of known paths and parameters.
- **Keeping page-level back links alongside the header arrow.** Rejected: each template grew its own wording and
  place; one header control is simpler and testable. In-screen links like "← Games" stay because they move within a
  screen.

## Implementation notes

- The plan put `data-trail-skip` only on the new slip form, which missed the no-upcoming-games empty state. It moved to
  the page's outer `<section>` so both states skip the trail.
- Bet pages share `/research/bet`, so keying the trail by path alone collapsed every bet into one entry. The key is now
  path plus query.
- Following a server parent link from an inner screen made the parent record the child as its previous entry, so
  parent and child could bounce. A back click now drops the current entry from the trail before navigating, without
  touching browser history. One `RecordBookHref` builder now owns the Record Book modes for both the member page and
  the group switch.
- The pagehide refresh does not fire on every phone, so back still lands on the right screen but may carry older
  filters. Bad or missing session storage leaves the server parent link in place.
- A new signed-in full-page GET route must be listed in `cmd/server/navigation_test.go`, or the route completeness
  check fails.
- The base branch's `ui-site-header` class and the new `data-app-header` marker both stay on the layout header. The
  header also renders when only `Page.Back` is set, which keeps page tests without a user seeing the arrow.
- The by-hand checks at 360 px in all three themes and in the installed apps still need a person.

## Follow-ups

- Run the by-hand phone checks from the design: 360 px in all three themes with a long group name and the sandbox
  button showing, and the installed iPhone and Android app flows (Live → slip → back, Record Book → member → slip →
  back → back, filtered pick board → player → back, create a slip → back, cold and warm alert opens).
- Decide whether a back arrow that hits a deleted slip should redirect to the slip's group week page instead of showing
  the 404.
