---
id: adr-pick-em-mode
title: Pick-Em mode for straight-up weekly game picks
type: decision
summary: Add a dedicated Pick-Em mode alongside shared parlay slips, using the app's existing cached slate, game lines, weather, and auto-grading while keeping betting strictly optional.
area: slips
touched:
    - GLOSSARY.md
    - internal/db
    - internal/db/migrations
    - internal/eval
    - internal/pickem
    - internal/refresh
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - glossary
    - pick-em
    - record-book
    - routes
    - schema
closed: "2026-12-20"
---

# Pick-Em mode for straight-up weekly game picks

## Context

Today, Sunday Parlay Club has one way to play a week: building shared parlay slips. That flow assumes the group wants to
pick lines or player props, wait on every member to hit a leg cap, finalize a shared ticket, and export or log a wager.

Friends who just want a casual weekly Pick-Em—tapping who wins each matchup across the slate—have no lightweight way to
play. Stuffing moneyline legs into a parlay slip forces betting mechanics onto a non-betting game and mixes casual picks
into parlay Record Book payouts and grades. Moving Pick-Em to a separate app splits the group across tools even though
Sunday Parlay Club already syncs the NFL schedule, game lines, stadium weather, live scores, and final results every
week.

## Goals and non-goals

**Why now:** The weekly slate, cached game lines, Open-Meteo weather, and auto-grading already live in SQLite at zero
extra API cost. Adding Pick-Em lets everyone in a group participate every week—even when they are not placing bets—on
top of data the app already fetches.

**Goals:**

- **One-tap weekly picking:** A member can pick the straight-up winner of any upcoming game in a week with a single tap
  per matchup on a phone-first slate.
- **Decision context inline:** Each matchup card shows cached game lines (spread, total, moneyline) and weather (outdoor
  conditions, temperature, and wind, or indoor status) without opening a research sheet or prop board.
- **Per-game kickoff lock:** Picks save immediately, stay editable until their game kicks off, and lock per game at
  kickoff with no group-wide finalize step.
- **Automatic grading and live view:** Picks track live scores while games are in play and auto-grade as Win, Loss, or
  Tie/Push from the same global game finals that grade parlay slips.
- **Season tracking over time:** Each group gets a Pick-Em season leaderboard, weekly breakdown, and member streaks
  alongside—but separate from—parlay Record Book stats.
- **Optional betting hand-off:** Turning chosen Pick-Em winners into a parlay slip is an explicit opt-in action, never
  required or assumed by the default flow.
- **Zero extra metered API spend:** Pick-Em reads cached slate, lines, and weather only and triggers no new paid odds
  calls.

**Non-goals:**

- Against-the-spread (ATS) picking, confidence points, survivor pools, or Monday-night score tiebreakers.
- Sportsbook export, parlay grading, Price tags, or construction linting inside the default Pick-Em flow.
- Money handling, entry fees, pot tracking, or paid league administration.
- Public leagues, cross-group leaderboards, or new roles and permissions outside existing groups.
- New scheduled background jobs or external data providers.

## Decision

Add a dedicated Pick-Em mode alongside shared parlay slips, using the app's existing cached slate, game lines, weather,
and auto-grading while keeping betting strictly optional.

### Before

```mermaid
flowchart LR
  Cache["Cached slate, lines, weather & finals"] --> Slips["Shared Parlay Slips"]
  Slips --> Export["Finalize, Export & Wagers"]
  Slips --> Record["Record Book (parlays)"]
```

### After

```mermaid
flowchart LR
  Cache["Cached slate, lines, weather & finals"] --> Slips["Shared Parlay Slips"]
  Cache --> PickEm["Pick-Em Mode (new)"]
  PickEm -. "optional: build slip from picks" .-> Slips
  Slips --> Export["Finalize, Export & Wagers"]
  Slips --> Record["Record Book (parlays)"]
  PickEm --> PickRecord["Pick-Em Leaderboard & History (new)"]
```

Pick-Em runs as its own lightweight weekly flow per group rather than a special kind of parlay slip. Reusing parlay
slips with a flag would drag in leg caps, group-wide finalization, combined odds, export, and unit/dollar accounting,
complicating both modes and polluting parlay Record Book stats.

Betting stays opt-in rather than assumed. Auto-creating a slip or prompting for a wager after making picks adds friction
for casual players; offering an explicit action to send selected picks into a new parlay slip gives bettors a bridge
without changing the default non-betting experience.

Matchup cards show only cached game lines and weather instead of the full pick board, props, or analyzer pills. Keeping
cards compact lets a member run through a 14-to-16-game NFL week in seconds on a phone while reusing data already in
SQLite.

- **Complexity (`medium`):** This spans storage, game-result auto-grading, phone-first picking UI, group-scoped season
  tracking, and an optional hand-off into slip creation, requiring consistent group and kickoff-lock contracts across
  those seams without subtle concurrency or external API redesigns.
- **Risk (`medium`):** It introduces persistent user picks and new interactive UI flows whose visual behavior is only
  partially covered by automated tests, while staying isolated from existing parlay slip math, live progress, and Record
  Book payout accounting so mistakes cannot corrupt parlay history.

## Overview

### Before

```mermaid
flowchart LR
  Cache["Cached slate, lines, weather & finals"] --> Grade["gradeSource / syncGrade"]
  Cache --> Slips["Shared Parlay Slips (slips & legs)"]
  Grade -->|"AutoGradeLegs"| Slips
  Slips --> Export["Finalize, Export & Wagers"]
  Slips --> Record["Record Book (parlays)"]
```

### After

```mermaid
flowchart LR
  Cache["Cached slate, lines, weather & finals"] --> Grade["gradeSource / syncGrade"]
  Cache --> Slips["Shared Parlay Slips (slips & legs)"]
  Cache -->|"read-only lines & weather"| PickEm["Pick-Em Mode (pickem_picks, /pickem)"]
  Grade -->|"AutoGradeLegs"| Slips
  Grade -->|"GradePickEmPicks (zero HTTP)"| PickEm
  PickEm -. "opt-in: POST /pickem/to-slip (1-5 ML legs)" .-> Slips
  Slips --> Export["Finalize, Export & Wagers"]
  Slips --> ParlayRec["Record Book (parlays)"]
  PickEm --> PickRec["Record Book (/record?mode=pickem)"]
```

## Consequences

- Easier: Members can tap through an entire weekly slate on a phone with cached spread, total, moneyline, and weather inline, without leg caps, group-wide finalization, or betting friction.
- Easier: Pick-Em adds zero metered Odds API or Parlay API calls because it reads cached SQLite data and grades directly from `FINAL` game scores.
- Easier: Keeping `pickem_picks` separate from `slips` and `legs` isolates casual picks from parlay Record Book totals, units, and payout accounting.
- Harder: Maintainers now carry two parallel picking and grading paths (`slips`/`legs` and `pickem_picks`) plus two Record Book modes (`parlays` and `pickem`).
- Harder: The bottom navigation bar holds five tabs (`Groups`, `This week`, `Pick-Em`, `Research`, `Record Book`), tightening label width on small phones.
- Revisit: If groups want ATS picking, confidence points, survivor rules, or Monday-night tiebreakers, model them explicitly rather than overloading straight-up `pickem_picks` grading.
- Revisit: Monitor SQLite write contention during Sunday kickoff rushes as group sizes grow; single-statement upserts keep write locks short today.

## Alternatives considered

- Reusing `slips` and `legs` with a Pick-Em flag was rejected because slips pull in leg caps, group-wide finalization, combined odds, export, and unit/dollar accounting that complicate casual play and risk polluting parlay stats.
- Auto-creating a parlay slip or prompting for a wager after picking was rejected so betting stays strictly opt-in instead of assumed for casual players.
- Showing full pick boards, player props, or analyzer pills on Pick-Em cards was rejected so members can scan a 14-to-16-game week quickly on a phone using only cached game lines and weather.
- Fetching external ESPN box scores to grade Pick-Em picks was rejected because straight-up outcomes only need `games.home_score` and `games.away_score`.

## Implementation notes

- The migration landed as `0040_pickem.sql` instead of the planned `0039_pickem.sql` because `0039_eval_game_cache.sql` already existed on the base branch.
- `syncGrade` grades parlay legs and Pick-Em picks independently and updates `GradeSource` once if either changed, so Pick-Em auto-grading runs even when `s.slips` is `nil`.
- Kickoff-lock refusals return HTTP `409 Conflict` and rely on `web/static/app.js` to surface an HTMX error toast; non-HTMX mutations redirect with `303 See Other`.
- Member Pick-Em history guards zero kickoff timestamps before formatting and falls back to `"Member <id>"` for former group members missing from `Store.Members`.
- `POST /pickem/to-slip` prices `ML` legs from cached odds (home book, FanDuel, DraftKings, any cached ML, or `-110` fallback) and reuses `nextSlipName` to avoid duplicate weekly slip names.
- Doc line budgets were bumped in `docs/reference/schema.md` (`640` to `660`) and `docs/reference/routes.md` (`730` to `760`) to fit the new table and routes.

## Follow-ups

None.
