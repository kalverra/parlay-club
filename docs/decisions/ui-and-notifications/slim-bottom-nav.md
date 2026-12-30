---
id: adr-slim-bottom-nav
title: Slim bottom navigation bar
type: decision
summary: Cut the bottom navigation bar from six tabs to three core Sunday tabs (Week, Live, Build), make the top-bar group switcher available for every user, place Pick-Em under Week and Record Book on group pages, and cap bottom-bar items at five.
area: ui-and-notifications
touched:
    - cmd/server
    - internal/groups
    - internal/web
    - web
    - web/static
    - web/tailwind
    - web/templates
related:
    - groups
    - pick-em
    - record-book
    - routes
    - slips
closed: "2026-12-30"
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

## Overview

The bottom bar now carries three icon-and-label tabs (**Week**, **Live**, **Build**), while the top header group switcher renders for every signed-in user. Pick-Em and Record Book moved into the Week hierarchy with back arrows, and every group card on `/groups` links straight to that group's Week and Record Book.

### Before

```mermaid
flowchart TD
  HDR["Top header<br/>(group menu only for 2+ groups)"]
  BAR["Bottom bar (6 text-only tabs)"] --> G["Groups"]
  BAR --> W["This week"]
  BAR --> L["Live"]
  BAR --> P["Pick-Em (no back arrow)"]
  BAR --> B["Build"]
  BAR --> R["Record (no back arrow)"]
  GROUPS["/groups cards"] -->|"manage only"| NONE["No Week or Record Book links"]
```

### After

```mermaid
flowchart TD
  HDR["Top header<br/>(group switcher for 1+ groups)"] --> G["Switch / Active group<br/>Manage groups"]
  BAR["Bottom bar (3 icon+label tabs, max 5)"] --> W["Week"]
  BAR --> L["Live"]
  BAR --> B["Build"]
  W --> P["Pick-Em (Week tab active, back to Week)"]
  W --> R["Record Book (back to Week)"]
  G --> GROUPS["/groups cards"]
  GROUPS -->|"Week link"| W
  GROUPS -->|"GET /groups/{id}/record"| R
```

## Consequences

- **Easier:** One-thumb scanning on a 375px phone is clearer with three one-word tabs and an icon plus active accent rail; single-group users reach group management from any screen instead of a dead end; Pick-Em and Record Book each have one obvious parent in Week, with back arrows and trail behavior that return cleanly; opening a group's Record Book from `/groups` switches the active group in one tap.
- **Harder:** Adding a bottom tab now touches both the `navTabs` icon name and a matching `tab-icon-*` template block in `layout.html`; screens whose retired tab is no longer in the bar deliberately render with no active tab, which future route work must account for.
- **Revisit:** Whether `/record` should eventually get its own highlightable tab or stay an unhighlighted inner screen; and whether the single-group switcher popover, which shows a direct Week link instead of a switch form, needs more than the Active badge and Manage groups link once group creation gets more traffic.

## Alternatives considered

- **Keep all six tabs** — rejected because each tab gets roughly 62px on a 375px phone, crowding labels and splitting attention across infrequent destinations.
- **Make Pick-Em a fourth bottom tab** — rejected because it duplicates the prominent summary card already on Week and is a once-a-week ritual, diluting the three core Sunday parlay modes.
- **Hide the group switcher for single-group users** — rejected because removing the Groups tab would strand solo users from creating or joining groups.
- **Replace the single-group Week link with the full `POST /groups/switch` form** — rejected during implementation; with one group there is nothing to switch to, so the popover links directly to the active Week page and keeps Manage groups one tap away.

## Implementation notes

- The planned phone header spacing changes (`ml-auto` wrapper, tighter gap and padding) were already on the base branch and already guarded by tests, so that part of the design shipped as-is with no code change.
- `week.html` already rendered its Group Record card link unconditionally, even before any slips settle; the phase added a regression assertion instead of a template change.
- Tab icons are owned by a new `NavTab.Icon` field (`calendar`, `signal`, `build`) matched to `{{define}}` blocks in `layout.html`; keying icons off raw tab literals would silently drop a glyph when a tab is renamed.
- The max-5 bar cap is enforced by a package-internal test in `internal/web/page_internal_test.go` because `maxNavTabs` stays unexported.
- `GET /groups/{id}/record` returns 404 for non-members and invalid IDs without setting the group cookie, and answers HTMX requests with `HX-Redirect` through the shared group redirect helper.
- `docs/reference/routes.md`'s line budget rose from 910 to 920 to carry the new navigation and redirect rules.
- `screenNames["/groups/{id}/week"]` remains "This week" in engagement code so existing metrics do not split.

## Follow-ups

- Do the visual pass the design called for at 375px and desktop across `paper-turf` and `redzone` themes: confirm Week, Live, Build (pick dock clearance above the 52px bar), Pick-Em, Record Book, and `/groups` look right with real data.
