---
id: groups
title: Groups
type: concept
summary: How groups split people into shared clubs, how invites and leaving work, how recurring slip schedules automate weekly slips, and how the active group scopes what a person sees.
tags: [groups, membership, invites, solo, scope, cookies, schedules]
---

# Groups

## Overview

```mermaid
flowchart LR
  User["Signed-in User"] -->|"pc_group cookie / Scope"| Active["Active Group"]
  Active -->|"Invite (/join/{token})"| Members["Group Members"]
  Active -->|"group_slip_schedules"| Ensure["EnsureWeekSlips"]
  Ensure -->|"Upcoming matching games"| Slips["Week Slips"]
  Slips -->|"Scoped stats"| Record["Record Book"]
```

A group is one club of people who share slips. It is the boundary for everything people see and change together. A
person can belong to more than one group, and every person starts in a group of one so solo play needs no separate mode.
There are no roles: every member can invite, reset the invite link, leave, and configure recurring slip schedules.

Weeks, games, odds, player matches, and `sync_state` stay global. Every group reads the same lines through the shared
cache, so a second group spends no extra Odds API credits.

## Membership

Three tables hold the boundary:

- `groups` holds the name, the invite token, and when the group was created. Names are not unique, so two clubs can both
  call themselves "Sunday Parlay Club".
- `group_members` pairs a group with a user and records when they joined. The pair is the primary key.
- `group_slip_schedules` holds recurring slip schedules for the group, defining the name, slip mode (`coop` or
  `versus`), optional Versus Hit chance rules (`chance_rule`, `chance_min_pct`, `chance_max_pct`), slate scope, legs per
  member, and active status. Schedule names are unique per group.

`auth.SignIn` creates a new user and a group named "Me" in one transaction. A known Google subject or email keeps the
user and the groups they already have. Anyone with a Google account can sign up; an invite is what adds someone to a
group that already has people in it. See [Access](access.md) for the sign-in flow.

`slips` carries `group_id NOT NULL`, and its unique key is `(group_id, week_id, name)`. A slip with the same name and
week in two groups succeeds in both. Each person's legs stay theirs after they leave a group.

## Recurring slip schedules

Groups configure recurring slip schedules (`group_slip_schedules`) to automate their weekly rituals:

- Each schedule defines a name, a mode (`coop` or `versus`, defaulting to `coop`), optional Versus Hit chance rules
  (`chance_rule`, `chance_min_pct`, `chance_max_pct`), a slate scope (`thursday`, `sunday_main`, `weekend`, or
  `full_week`), a leg limit per member (1–5, defaulting to 2), and an active toggle (`is_active`). Names are unique
  within a group. Solo groups (1 member) hide the Versus option and automatically display Co-Op slips as
  **Single-Player** (see [Slips](slips.md#slip-modes-and-versus-slips)). `weekend` (`Weekend Slate`) matches Saturday,
  Sunday, and Monday kickoffs in Eastern time, fitting late-season Saturday slates and NFL playoff weekends without
  opening Thursday games.
- Every group starts with a default active schedule: `Main Sunday Slip` (`sunday_main`, 2 legs). Existing groups were
  backfilled with this schedule in migration 0009.
- When resolving a group's active week, `EnsureWeekSlips` checks for slips matching each active schedule and creates
  missing ones with all active group members, copying the schedule's `mode`, Versus rules, and `schedule_id`. It skips
  any schedule already marked skipped for that week in `group_slip_schedule_skips` (recorded when a member deletes that
  week's generated recurring slip, while future weeks continue generating normally; see
  [Slips](slips.md#editing-and-locking)). When the week already has stored games (`GamesForWeek`), `EnsureWeekSlips`
  also skips any missing schedule whose `slate_scope` has no upcoming non-final game (`status != FINAL` and
  `now < kickoff`)—so playoff weeks without Thursday games or completed weeks do not gain empty or dead slips. Cold
  weeks with no stored games still create every active, unskipped schedule, and existing slips are never removed or
  modified.
- Members can toggle schedules on or off, edit their slate scope or leg count, add new schedules, or delete them.
  Pausing a schedule stops auto-creation for future weeks without modifying existing slips.
- Members can also create ad-hoc one-off slips for the current week without a schedule (`schedule_id` is null). These do
  not recur in future weeks.

## The active group

The browser carries a signed `pc_group` cookie holding a group ID. `groups.Scope`, mounted after `RequireUser`, resolves
the request's group:

1. Read `pc_group`.
2. Load the person's memberships with `ForUser`, oldest membership first.
3. Use the cookie's group only when it is in that list.
4. Otherwise fall back to the first group and write it back to the cookie, so the fallback sticks.

A missing, forged, expired, or stale cookie is only a fallback. It never grants access. A signed-in person with no group
gets a 500, because `SignIn` always creates one and a missing membership is a real inconsistency.

Handlers read the chosen group with `groups.From` and pass its ID into queries. They never build a group filter
themselves. The top bar reads `groups.Options`, which lists the person's groups from what `Scope` already loaded, with
the active one marked.

Opening `/groups/{id}/week` makes that group active and always renders the per-group overview page rather than
redirecting to a single slip or showing an inline create-slip form. The route refuses a group the person does not belong
to with a 404. Opening a slip from another of their groups switches the active group the same way, so a shared link
always lands in the right club. `GET /groups/{id}/record` uses the same membership check, sets `pc_group`, and sends a
member with a 303 to `/record`.

Logging out clears `pc_group` with the session, so a shared browser forgets the choice. Leaving the active group moves
the cookie to another group.

## Invites

Every group has one `invite_token`: 16 random bytes as 32 lowercase hex characters. It is a bearer secret. The `/groups`
page shows the full link with a copy button. Resetting the link mints a new token and kills the old one immediately.

The link is `BASE_URL + /join/{token}` when `BASE_URL` is set. Without it, the app falls back to the request's host and
`X-Forwarded-Proto`. That fallback is right on a direct HTTP request, but a proxy that rewrites `Host` (Cloudflare in
front of Cloud Run) makes the request host an internal hostname. `BASE_URL` is what keeps a pasted link on the public
domain.

- `GET /join/{token}` shows "Join {group}?" and the group's active members. It names the group and the people, nothing
  else.
- A signed-out visitor is sent to `/login` with the invite path kept in the signed `pc_oauth` cookie. Only a `/join/`
  path is accepted as a post-sign-in destination, so the return path can never send a browser off-site.
- `POST /join/{token}` adds the membership and makes the group active. Joining twice changes nothing.
- An unknown or reset token gets a 404.

`POST /groups/{id}/reset-invite` and `POST /groups/{id}/leave` check that the caller belongs to the group in the path,
so a stranger cannot learn which groups exist.

## Leaving

`POST /groups/{id}/leave` removes only the membership row. The person's legs stay on the group's slips, and the rest of
the group keeps its history. Leaving your only group is refused with "You can't leave your only group." A non-member
gets a 404.

## What a group scopes

The group is the filter for shared data:

- The landing page lists every group the person belongs to, and `/live` gathers active and live-eligible slips across
  every group the person belongs to (joined through `group_members` in `ActiveSlipsForUser`). The slip screens and the
  Record Book read the active group.
- A route that names a group or slip requires membership, whatever `pc_group` says. A non-member gets a 404, the same as
  a missing slip. A member opening a slip from another of their groups switches the active group.
- Recurring slip schedules belong to the group; listing or modifying schedules requires membership in that group.
- Live streams check membership before subscribing, so a stream never carries another group's slip. `slip:{id}` topics
  stay private; `week:{weekID}` topics are signals with no group data.

The Record Book is per group: its record, leaderboard, streaks, and badge count only the active group's slips, and a
solo player gets a record of one. Grading stays global, because a game result is the same for everyone.

The slip routes, live streams, and seeding that use these rules ship with the changes that build them. This change lands
the schema, the scope check, and the group screens.

## Screens

`/` is the landing page. It splits groups into a solo section and a multiplayer section. Solo groups render one
`1P SINGLE PLAYER` card each under `SELECT MODE` with the group name and season record/streak, carrying its mode on a
left rail like every other group card; no card is drawn as the selected one. Other groups render under
`MULTIPLAYER · YOUR GROUPS` as matching flat cards with a player count (`4P`, `6P`) and a mode emblem whenever a slip is
active. Each card also lists the group's active members with their avatars and names. Each card shows the viewer's next
step on the group's highest-priority slip of the latest week ([Groups home summary](slips.md#several-slips): "Pick 1
more", "Waiting on Ben", "Ready to place", or "No slip yet"). Oldest-first order holds within each section, and each
card opens that group's overview at `/groups/{id}/week`. A person with one group skips the list: `/` sends them straight
to `/groups/{id}/week`. The list holds no live stream; the browser refetches it when the tab becomes visible.

`/groups/{id}/week` is the per-group overview landing page, split into **Now** and **Club**. Now opens with the group
name and `+ New slip`, then the draft card when one is in progress, the spotlight ticket cards for active or upcoming
slips (ordered by urgency and earliest deadline) or a quiet-state `"No active slip right now"` card with
`+ Start a slip` when none qualify, and the Pick-Em summary card opening `/pickem?week={id}`. For a live Versus slip,
the spotlight card shows only the viewer's own ticket (and omits the live bar when the viewer has no legs on it),
keeping its status line. Club is one compact card below Now with the 3-metric group record snapshot (`W–L`, `Streak`,
`Graded`), the latest recap link when one exists, one `Record Book →` link to `/record?season={season}`, and one link to
`/groups` showing the member count (`invite & schedules`). Recent graded slips live in the Record Book (`Every slip`),
ungraded open or locked slips stay on `/live`, and recurring schedules live on `/groups`.

`/live` is the cross-group Live today board accessible from the bottom bar. It shows active live slips and upcoming
locked or pre-reveal Versus slips as a compact strip above one merged card per game those slips touch (score, clock,
viewer's legs with live chances, and the last play that moved one) over one SSE stream (`/live/events`). Unjoined groups
never appear; tapping a slip or leg opens `/slips/{id}` and switches `pc_group` to that slip's group. See
[Live updates](live-updates.md).

`/groups` manages the caller's groups. Each card shows the invite link with copy and reset, direct **Week**
(`/groups/{id}/week`) and **Record Book** (`/groups/{id}/record`) links, a leave button when the person has more than
one group, and a note when they do not. The active group's card also renders its **Recurring schedules** section with
inline active/leg/delete controls, `+ Add recurring slip` (`/slips/new?mode=recurring`), and the solo `/slips/new` link.
A create form names and starts a new group. The Record Book link checks membership, makes that group active, and
redirects to `/record`.

The top bar shows the group switcher for one or more groups. With one group its popover lists that group and
**Manage groups**; with more than one it shows the active name, and tapping it opens a sheet of groups plus
**Manage groups** (`/groups`). Picking a group sets `pc_group` and answers with a new screen instead of reloading the
old one. From Record Book, Pick-Em, or Build, the switch stays on that screen for the new group. From anywhere else it
lands on the group's week page. See [Routes](../reference/routes.md#groups) for the query and header rules.

## Trade-offs

- No roles or permissions. Every member can invite, reset the link, leave, and configure recurring schedules. A group is
  a boundary for what people see, not a permission system.
- Invite links are bearer secrets. 128-bit tokens, one-click reset, and a join page that shows only names limit the
  harm.
- Invite links trust `BASE_URL` over request headers, so a rewriting proxy cannot leak an internal hostname into a
  pasted link. The cost is that a request on another hostname still gets the configured one.
- Open sign-up means a stranger can reach the app. The shared cache and the credit floors bound the cost, and a stranger
  sees only their own solo group.
- You cannot leave your last group, so there is always somewhere for a slip to live.
- There is no discovery, search, or public group list. Joining takes a link a member shares.
- A group is not a database. All groups share one SQLite file, one cache, and one instance.

## Related

- [Access](access.md): Google sign-in, the session cookie, and the `pc_oauth` return path.
- [Database schema](../reference/schema.md): the `groups`, `group_members`, `group_slip_schedules`, and `slips` tables.
- [Routes](../reference/routes.md): group and slip schedule HTTP endpoints.
- [Configuration](../reference/config.md): the values startup requires.
- [Architecture](../../plan/architecture.md): routes, middleware, and the single-instance constraints.
- [Product](../../plan/product.md): slips, screens, and the Record Book.
