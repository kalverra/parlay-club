---
id: pick-em
title: Pick-Em
type: concept
summary: How straight-up weekly game picks work alongside shared parlay slips, with per-game kickoff locks, post-kickoff reveals, and zero-API auto-grading.
tags: [pick-em, picks, kickoff-lock, auto-grading, groups]
---

# Pick-Em

## Overview

```mermaid
flowchart LR
  Weeks["weeks & games<br/>(scores, status, weather)"] --> PickUI["GET /pickem<br/>PUT/DELETE /pickem/picks"]
  Odds["odds<br/>(cached game lines)"] -->|"read-only"| PickUI
  PickUI --> Picks[("SQLite: pickem_picks")]
  Weeks --> Overview["GET /groups/{id}/week<br/>Pick-Em summary card"]
  Picks --> Overview
  Weeks --> Grade["internal/refresh/grade.go<br/>syncGrade"]
  Grade -->|"GradePickEmPicks"| Picks
```

Pick-Em lets a group make straight-up winner picks for every NFL game in a week without touching shared parlay slips,
leg caps, finalization, or sportsbook export. All state lives in the group-scoped `pickem_picks` table, and every page
and mutation reads cached SQLite data only with zero metered odds API calls.

## Storage and group scope

Each row in `pickem_picks` is keyed by `(group_id, game_id, user_id)`, so every member holds at most one pick per game
in a group. Switching teams upserts the row in place, and clearing removes it. `internal/db/pickem.go` enforces the
active group scope on every query and mutation, and `result` reuses `PENDING`, `WON`, `LOST`, and `PUSH`.

## Kickoff lock and group visibility

`internal/pickem` holds the pure rules shared by handlers and tests:

- **Editable window (`CanEdit`):** A pick can be set, switched, or cleared only when the game is `SCHEDULED` and the
  injected server clock (`deps.now()`) is before `game.Kickoff`. Requests after kickoff return `ErrPickLocked` (HTTP 409
  Conflict).
- **Pre-kickoff privacy:** Before a game locks, a card shows only the viewer's own selection and a neutral count of how
  many group members have picked (for example, "3 picked"), avoiding copycat picks.
- **Post-kickoff reveal:** Once kickoff passes or the game leaves `SCHEDULED`, the card reveals which group members
  picked the away team versus the home team.

## Weekly picking flow

Members reach Pick-Em from the compact summary card on `/groups/{id}/week`, one tap from the **Week** bottom tab. The
overview card shows `"Make your Week N picks"` when the viewer has no picks, or `"X of Y picked"` with a direct link to
`/pickem?week={id}`.

On `/pickem`:

- The **Week** bottom tab stays active, and the header back arrow returns to the active group's week page.
- A week switcher lets members move across stored weeks.
- Each game card shows cached spread, total, and moneyline values (when already synced) plus the weather badge. Team
  moneyline prices carry their chance from the cached odds, labeled `implied` when no market reference exists.
- Missing odds never block picking; the card simply omits the line strip.
- Tapping a team calls `PUT /pickem/picks`, and tapping the selected team again calls `DELETE /pickem/picks/{gameID}`.
  HTMX requests swap only the updated card plus out-of-band updates for the progress strip (`#pickem-progress`) and the
  slip hand-off trigger (`#pickem-to-slip`). Non-HTMX requests redirect with `303 See Other`.

## Optional parlay slip hand-off

When the viewer has at least one upcoming (unlocked) Pick-Em pick for the week, `/pickem` offers a **Build parlay slip**
button that opens a dialog listing their upcoming picks with checkboxes (pre-selecting up to 5). Each pick shows its
chance beside its price, resolved from the cached odds the handler already loads through the analyzer fair-reference
seam; a pick with no market reference shows its raw-price chance labeled `implied`. Submitting `POST /pickem/to-slip`
validates 1–5 unlocked games that the viewer has picked, creates an `OPEN` one-off custom slip (`Week N Pick-Em`,
appending `#2`, `#3`, ... if that name is already taken in the week), adds one `ML` leg per selected game priced from
cached odds (preferring the viewer's home book, then FanDuel, DraftKings, or any cached ML price, defaulting to `-110`
when unpriced), and redirects to `/slips/{id}`. Normal Pick-Em picking, locking, grading, and Record Book tracking never
touch `slips`, `legs`, or `wagers`.

## Auto-grading

`gradeSource` in `internal/refresh/grade.go` checks `PendingPickEmOnFinalGames` alongside pending slip legs. When a game
reaches `FINAL`, `syncGrade` grades every `PENDING` Pick-Em pick directly from `games.home_score` and `games.away_score`
using `pickem.GradePick`: higher score grades `WON` or `LOST`, and equal scores grade `PUSH`. No ESPN box score or odds
request is made.

## Related

- [Routes](../reference/routes.md#pick-em): `GET /pickem`, `PUT /pickem/picks`, `DELETE /pickem/picks/{gameID}`, and
  `POST /pickem/to-slip`.
- [Database schema](../reference/schema.md): the `pickem_picks` table and indexes.
- [Groups](groups.md): how the active group scopes picks.
- [Data refresh](data-refresh.md#auto-grading): background refresh and `syncGrade` scheduling.
