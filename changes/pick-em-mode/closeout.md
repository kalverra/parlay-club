# Close-out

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
