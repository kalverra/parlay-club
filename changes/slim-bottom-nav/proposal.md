---
slug: slim-bottom-nav
status: implementing
created: "2026-12-30"
summary: Cut the bottom navigation bar from six tabs to three core Sunday tabs (Week, Live, Build), make the top-bar group switcher available for every user, place Pick-Em under Week and Record Book on group pages, and cap bottom-bar items at five.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T16:35:41Z"
area: ui-and-notifications
complexity: medium
risk: medium
---

# Slim bottom navigation bar

## Context

The bottom navigation bar holds six text-only tabs: Groups, This week, Live, Pick-Em, Build, and Record. On a 375px
phone screen, each tab gets roughly 62px of width, leaving little breathing room and forcing a two-word label ("This
week") beside five one-word labels. Groups is a club switcher rather than a daily destination, Record Book is scoped to
one group at a time, and Pick-Em is a once-a-week ritual that already has a live summary card on the Week screen.

Today, users in a single group also have no top-bar group menu at all—only a plain link back to their Week page—so
dropping Groups from the bottom bar without updating the header would strand single-group users from creating or joining
groups.

## Goals and non-goals

**Why now:** We are tightening the phone-first layout so primary Sunday actions are faster to scan and tap with one
thumb, with crisp icon-plus-label tabs that fit comfortably on narrow screens.

**Goals:**

- Cut the bottom bar from six text-only items to three one-word icon-and-label tabs: **Week**, **Live**, and **Build**.
- Show the top-bar **Groups** switcher menu for all signed-in users (including single-group users) so switching,
  creating, and managing groups stay one tap away on every screen.
- Keep **Pick-Em** nested inside **Week** (via its weekly summary card, with a header back arrow returning to Week and
  the Week tab kept active).
- Expose **Record Book** cleanly on both the active group's **Week** page and every group card on the **Groups**
  management page (switching active group automatically when opened from a specific group card), with a header back
  arrow on Record Book.
- Keep all existing URLs working so bookmarks, notifications, and shared deep links do not break.
- Tighten top-bar horizontal spacing on phones so the group switcher stays readable alongside other header controls at
  375px.
- Enforce a hard maximum of five bottom-bar items in automated tests so navigation cannot quietly bloat again.

**Non-goals:**

- Deleting or rewriting the Record Book, Pick-Em, or Groups features themselves.
- Breaking existing deep links or bookmarks to `/`, `/groups`, `/record`, or `/pickem`.
- Adding universal search to the top bar (handled in its own change).

## Decision

Narrow the bottom bar to the three core Sunday parlay tabs (**Week**, **Live**, **Build**) with icons above one-word
labels. Always render the top-bar group menu for signed-in users (even with one group) so **Groups** management stays
reachable everywhere, nest **Pick-Em** under **Week**, and link directly to each group's **Record Book** from both its
Week page and the Groups management page. Keep every existing URL working and give relocated screens a proper header
back arrow.

### Before

```mermaid
flowchart TD
  HEADER["Top header<br/>(group menu hidden for 1 group)"]
  BAR["Bottom bar (6 text-only tabs)"] --> G["Groups"]
  BAR --> W["This week"]
  BAR --> L["Live"]
  BAR --> P["Pick-Em"]
  BAR --> B["Build"]
  BAR --> R["Record"]
```

### After

```mermaid
flowchart TD
  HEADER["Top header<br/>(group menu for 1+ groups)"] --> G["Groups & Manage groups"]
  BAR["Bottom bar (3 icon+label tabs, max 5)"] --> W["Week"]
  BAR --> L["Live"]
  BAR --> B["Build"]
  W --> P["Pick-Em (back -> Week)"]
  W --> R["Record Book (back -> Week)"]
  G --> R
```

**Why this beats alternatives:** Keeping all six tabs crowds narrow phones and splits attention across infrequent
destinations. Keeping Pick-Em as a fourth bottom tab duplicates an entry point that already sits prominently on Week and
dilutes the three core Sunday parlay modes. Hiding the group menu for single-group users would create a navigation dead
end once the Groups tab is removed.

**Complexity (`medium`):** This coordinates global shell layout, bottom-tab definitions, single-group header menu
behavior, back-arrow parents and trail rules for relocated screens, per-group Record Book switching from Groups, and
updates across layout, route, and navigation tests.

**Risk (`medium`):** Changing the shared header and bottom bar affects every authenticated screen and updates active-tab
and header-link contracts across multiple test suites; automated tests verify tab counts, links, and routes, while thumb
comfort and spacing at 375px need a quick visual check across themes.

**Philosophy check:** Fewer, clearer tabs make the app easier to scan and tap on a phone on Sunday without pushing
anyone to bet more or changing how odds and Hit chances appear. It introduces no new gambling terms or claims about
beating Vegas.
