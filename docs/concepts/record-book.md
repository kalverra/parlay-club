---
id: record-book
title: Record Book
type: concept
summary: How a group's season Record Book aggregates replayed graded slips, chronological streaks, active-leg Units P/L, member rankings, 14 praise/insult tags with clickable explanations, personal Dollar P/L, and per-member bet history.
tags: [record-book, record, leaderboard, streaks, units, wagers, parlay-terrorist, tags, member-history, grading, replay, seasons]
budget:
  max_lines: 260
  reason: One page for season standings, tags, Dollar P/L, and member history, which share the same replayed-slip rules.
---

# Record Book

## Overview

```mermaid
flowchart LR
  DB[("SQLite: slips, legs, leg_votes, wagers, pickem_picks")] --> Svc["record.Service (internal/record)"]
  Replay["replay.Cache: replayed Parlay and Value grades"] -. "fail-soft" .-> Svc
  Svc --> Build["record.Build & BuildTransparency (pure core)"]
  Svc --> Charts["internal/record/charts.go (inline SVGs)"]
  Svc --> Outcome["analyzer.ClassifyProcessResult (Parlay letter)"]
  Svc --> PickEm["pickem.BuildRecord (batched users)"]
  Svc --> Web["internal/web/record.go"]
  Charts --> Web
  Web --> Board["GET /record?season="]
  Web --> Member["GET /record/members/{id}?season="]
```

The Record Book (`GET /record?season=`) turns a group's graded Co-Op slips for one NFL season into a group summary, a
member leaderboard with earned tags, a **How the grades held up** transparency rollup, a graded slips list with Process
vs. Outcome badges, and per-member bet history drill-downs (`GET /record/members/{id}?season=`). A **Co-Op | Versus |
Pick-Em** toggle switches the same routes to `?mode=versus` (Versus standings vs. The House) or `?mode=pickem`
(straight-up Pick-Em standings).

`record.Service` (`internal/record/service.go`) owns season resolution, SQLite loading, replay grade lookups, batched
Pick-Em user loading, precomputed member bet history (including sole-killer and Process vs. Outcome classification),
slump nudges, and single-slip Process vs. Outcome lookups. The web handler parses HTTP query params and formats the
returned season reports into view models. The aggregation core—pure `record.Build`, transparency rollups, and tag
evaluation—stays database-, HTTP-, and clock-free inside `internal/record`. The settled slip page (`GET /slips/{id}`)
reads the same service for its Process vs. Outcome stamp and slump nudge.

## Season selection and group scope

Every query (`internal/db/record.go`) is scoped to the active group:

- `SeasonsForGroup` and `GradedSeasonsForGroup` list seasons with slips (newest first) for the season selector.
- When `?season=` is omitted, `GET /record` and `GET /record/members/{id}` default to the latest season with graded
  slips, falling back to the latest season with any slip, the latest loaded week's season, or the current calendar year.
  An invalid or non-positive `?season=` returns 400 Bad Request.
- `RecordUsersForGroupSeason` includes every current group member and any user who authored a leg on a graded slip in
  that group and season, so members who leave a group keep their historical stats on the leaderboard.
- `VotesForGroupSeason` sums net vote tallies per leg on graded slips in that group and season.
- Pre-kickoff grades come from `replay.Cache.GetOrCompute` (`internal/replay`), called by `record.Service`, which
  rebuilds each settled slip's pre-kickoff games and archived odds, fills player positions, and calls
  `analyzer.ReviewSlip`. `RecordGrades.Slips` holds each slip's **Parlay letter** and `RecordGrades.Legs` each priced
  leg's **Price tag** (`Good Price`, `Fair Price`, or `Rip Off`), the same labels the slip showed before kickoff. The
  Record Book and its Process vs. Outcome stamps read the Parlay letter because this page grades the ticket as built,
  not the result. The cache is keyed by group and season, and a leg or slip settlement or deleting a `GRADED` slip
  invalidates that group's entries (via `onGradeChange`) while a sandbox reset clears all of them. If replay fails or no
  cache is configured, `record.Service` logs a warning and returns empty grades so non-grade stats and tags still
  render.

## Group totals and streaks

`record.Build` considers only `GRADED` slips with a WON, LOST, or PUSH result:

- **Group record and Units P/L:** Counts Wins, Losses, and Pushes, and sums
  `parlay.Units(slip.Result, parlay.CombinedOdds(activeLegs))` across graded slips using active leg odds (VOID/PUSH drop
  out), independent of personal wager odds.
- **Chronological streaks:** Slips are sorted by (Season, SeasonType, WeekNum, CreatedAt, ID). LongestWin/LongestLoss
  track consecutive WON/LOST runs; a PUSH resets both counters to 0.

## Member leaderboard

Every user with at least one leg on a graded slip in the season gets a row:

- **Hit% and qualification (`MinDecidedLegs = 6`):** HitPct is WON / (WON + LOST) * 100 once a member reaches 6 decided
  legs. Below 6 decided legs, HitPct renders "–" and the member sorts after all qualified members. Ordering is qualified
  first by HitPct descending, then WonLegs descending, DecidedLegs descending, Name ascending (case-insensitive), and
  UserID ascending.
- **Implied-odds lift (`ImpliedLift`):** Once a member reaches 6 decided legs with valid odds, `ImpliedLift` measures
  HitPct minus the mean sportsbook implied win probability across those legs (in percentage points).
- **Avg leg odds:** Arithmetic mean of `parlay.AmericanToDecimal` over WON, LOST, and PUSH legs (excluding VOID,
  PENDING, and NEEDS_GRADING), converted back via `parlay.DecimalToAmerican`.
- **Parlay Terrorist:** Counts graded slips with Result == LOST where *exactly one* leg was LOST, credited to that leg's
  owner. Multi-loser slips do not count. Every member tied for the highest count (> 0) receives the Parlay Terrorist
  badge.
- **Personal Dollar P/L:** Sums net wager outcome via `parlay.WagerPL` across the member's logged wagers on graded
  slips, deducting any non-refundable `protection_fee_pct` surcharge (`WON` adds
  `parlay.NetProfit(stake, parlay.AmericanToDecimal(w.Odds), w.BoostPct, w.ProtectionFeePct)`, `LOST` subtracts `stake`
  plus the fee, and `PUSH` subtracts the non-refundable fee, or `0` when `0%`). Members with zero logged wagers show
  "–", distinct from "$0.00".

On phones (below `sm:`), each member renders as a compact card; at `sm:` and wider, the leaderboard renders as a table.
Each member links to `/record/members/{id}?season=`.

## Member tags and clickable explanations

`internal/record/tags.go` evaluates 14 deterministic season tags (7 praise, 7 insult) from each leg's replayed Price
tag. Every tag requires both a minimum sample size and a clear performance threshold. Earned tags are ordered
deterministically: praise tags in catalog order, followed by insult tags with Parlay Terrorist first.

| Tag | Tone | Qualification rule |
| --- | --- | --- |
| Natural | Praise | Win >= 60.0% of 3+ decided `Rip Off` legs (min 3 wins) |
| Ball Knower | Praise | ImpliedLift >= +12.0 pts across 6+ decided legs with valid odds |
| Film Room God | Praise | Win >= 75.0% of 4+ decided `Good Price` or `Fair Price` legs |
| Sniper | Praise | Win >= 50.0% of 3+ decided +120 or longer legs (min 2 wins) |
| The Backpack | Praise | Hit >= 65.0% across 8+ decided legs with TerroristCount == 0 |
| Heater | Praise | Active consecutive decided leg win streak >= 5 (PUSH/VOID skipped) |
| Told You So | Praise | Win >= 60.0% of 3+ decided net-downvoted legs (min 2 wins) |
| Parlay Terrorist | Insult | Tied for group max TerroristCount > 0 (sole losing leg on lost slip) |
| Certified Donkey | Insult | ImpliedLift <= -12.0 pts across 6+ decided legs with valid odds |
| Glue Eater | Insult | Win <= 35.0% of 4+ decided `Good Price` or `Fair Price` legs |
| Vegas's Favorite Idiot | Insult | Win <= 20.0% of 4+ decided +120 or longer legs |
| Scared Money | Insult | Average leg odds <= -220 across 6+ decided legs |
| Stinker | Insult | Active consecutive decided leg loss streak >= 5 (PUSH/VOID skipped) |
| Fraud | Insult | Win <= 35.0% of 3+ decided net-upvoted legs |

Each tag renders as a clickable `<button type="button" data-tag-explain>` chip—kept outside the member profile link so
tapping a tag never triggers navigation. Tapping any tag opens the shared `#tag-explain-dialog` sheet
(`web/templates/partials.html` and `web/static/app.js`), showing the tone pill, tag name, the member's specific
qualifying stats (Explanation), and the plain-English Rule.

## How the grades held up

When pre-kickoff replay grades are available, `GET /record?season=` renders a phone-first **How the grades held up**
section between the leaderboard and the graded slips list. It hides cleanly when no replay grades exist for the season.

- **Low-sample variance note:** Shown whenever the season has fewer than 10 replay-graded slips or fewer than 20 decided
  replay-graded legs, reminding the group that small samples swing.
- **By Parlay grade (A–F):** Slip count, W-L(-P) record, active-leg Units P/L, average implied ticket hold %, and
  Process vs. Outcome counts (Clean Hit / Tough Beat for A–B, Total Bailout / Book Donation for C–F).
- **By Price tag (Good Price, Fair Price, Rip Off):** Decided leg count, W-L record, hit %, flat-unit Units P/L, ROI %,
  and average leg odds.
- **Hit-chance calibration:** Decided legs grouped into the four analyzer Hit-chance buckets (65%+, 45–65%, 25–45%,
  <25%), comparing average expected Hit chance against actual hit %.
- **Construction checks:** Compares settled slips that had Red linter warnings, clean builds (no Red warnings), and
  slips with Green stacks by slip count, record, and Units P/L.
- **Group scope link:** A footer note keeps the section scoped to **This group** and links to
  `/docs/market-eval?from=/record` for full-slate NFL market results.

## Graded slips

Below the member leaderboard, `/record?season=` lists the season's graded slips newest first (`record.Service` reverses
the oldest-first `GradedSlipsForGroupSeason` slice) in a divided arcade Match Log card. Each row links to `/slips/{id}`:

- **Mode emblem, week, slip name, Units P/L:** Fixed-width `1P`/`CO` square, week label, slip name, and Units P/L
- **Parlay grade pill** (`Parlay A`–`Parlay F`, omitted when the replayed slip has no Parlay letter; the slip's one
  grade, the same letter its surfaces showed before kickoff)
- **Process vs. Outcome stamp and summary** (`analyzer.ClassifyProcessResult` from the slip's Parlay letter and the
  settled slip result, omitted for pushes or ungraded slips):
  - **Clean Hit** (A–B, Won): *"Good build, and it paid."*
  - **Tough Beat** (A–B, Lost): *"Good build, didn't land. That's variance."*
  - **Total Bailout** (C–F, Won): *"Shaky build, but it hit."*
  - **Book Donation** (C–F, Lost): *"Shaky build, and it didn't land."*
- **Outcome stamp** (`WON`, `LOST`, or `PUSH`)

## Member bet history

`GET /record/members/{id}?season=` (`web/templates/record_member.html`) drills into one member's season performance:

- **Group privacy:** Only users returned by `RecordUsersForGroupSeason` for the active group and resolved season are
  visible; any other user ID returns 404 Not Found.
- **Header and summary:** The header back arrow points to `/record` with the same mode and `?season=`, then has the
  season selector, member avatar and leaderboard rank, clickable Tags strip, and a 4-stat summary strip (Legs, Hit %
  with implied-odds lift, Avg odds, Dollar P/L).
- **Graded leg log:** Lists every leg authored by the member on graded slips in that season, ordered newest week and
  slip first (Season DESC, SeasonType DESC, WeekNum DESC, CreatedAt DESC, SlipID DESC, LegID ASC). Each card links to
  `/slips/{id}` and shows the week label, slip name, slip result, slip Parlay grade (`Parlay {Grade}` when present),
  slip Process vs. Outcome stamp (`Clean Hit`, `Tough Beat`, `Total Bailout`, or `Book Donation`), selection, market
  label, odds, leg Price tag badge (omitted when ungraded), net vote tally (when non-zero), a Sole killer badge when
  that leg was the sole loser on a lost slip, and the leg result.

## Versus mode (`?mode=versus`)

Passing `?mode=versus` to `GET /record` or `GET /record/members/{id}` switches the Record Book to graded Versus match
standings computed by pure `record.BuildVersus` (`internal/record/versus.go`) on top of `slips.RankVersus`. The **Co-Op
| Versus | Pick-Em** toggle preserves the active `?season=` parameter, and the season selector keeps the active mode.

- **Strict Co-Op isolation:** Co-Op Record Book queries (`internal/db/record.go`, `internal/db/wagers.go`) and
  `internal/replay` filter to `mode = 'coop'`, so Versus slips never alter Co-Op W-L, Units P/L, Parlay Terrorist
  badges, tags, or slump nudges. Versus queries load only `mode = 'versus'` graded slips, legs, users, and wagers.
- **Group vs. House summary:** `GET /record?mode=versus&season=` shows total graded Versus matches, rounds where the
  group beat **The House** (at least one casher), rounds **The House** won (1st place), and total cashers.
- **Member leaderboard:** Ranked by **Crowns** (1st-place finishes) DESC, then **Cashes** (Beat-the-House tickets) DESC,
  then flat-unit **Units P/L** (`1u` per entered match) DESC, then **Avg legs hit** DESC. Also displays **Podiums** (top
  3), **Matches entered**, **Legs hit / total**, and personal **Dollar P/L** from logged Versus wagers. DNS
  (incomplete/rule-invalid) entries are ignored.
- **Graded Versus slips list:** Newest first in a divided arcade Match Log card: `VS` emblem, week, slip name, rules
  summary, entered count, winner line, podium pills, and a `HOUSE`/`PUSH`/`1ST / N` stamp linking to `/slips/{id}`.
- **Member Versus history:** `GET /record/members/{id}?mode=versus&season=` shows that member's Versus summary and
  entered matches newest first with rank, `Beat The House` / `Lost to House` / `Push` pill, legs hit, combined odds, and
  individual leg results. Non-members return 404 Not Found.

## Pick-Em mode (`?mode=pickem`)

Passing `?mode=pickem` to `GET /record` or `GET /record/members/{id}` switches the Record Book to straight-up Pick-Em
standings computed by pure `pickem.BuildRecord` (`internal/pickem`). The **Co-Op | Versus | Pick-Em** toggle preserves
the active `?season=` parameter, and the season selector keeps the active mode.

- **Complete isolation:** Pick-Em reads only the Pick-Em picks, games, and batched Pick-Em user query (fetching current
  members and departed season pickers in one query). It never alters parlay group totals, Units P/L, Dollar P/L, tags,
  or transparency rollups, and parlay slips never appear in Pick-Em mode.
- **Standings and streaks:** `GET /record?mode=pickem&season=` shows group accuracy, a member leaderboard ranked by Win%
  (6+ decided picks to qualify, unqualified members sorted below by wins), current and longest win/loss streaks, weeks
  played, and a newest-first weekly breakdown highlighting each week's top picker(s).
- **Member pick history:** `GET /record/members/{id}?mode=pickem&season=` shows that member's Pick-Em summary and graded
  picks grouped newest week first, with team logos, final scores, picked team, and `WON`/`LOST`/`PUSH` pills.
  Non-members return 404 Not Found.
- **Zero metered API spend:** Both Pick-Em Record Book views read SQLite only and never kick odds refreshes.

## Season charts and point inspection

Pure Go builders in `internal/record/charts.go` render inline SVG charts from the same season reports shown in the
tables below—no JS charting library, extra table, or API call. Charts use a fixed 320-wide viewBox and semantic theme
tokens.

### Minimum-point thresholds

Each chart checks its threshold independently and hides cleanly when fewer than 2 qualifying points exist. If replay
grades are missing, Season Units P/L still renders with neutral dots while Process vs. outcome hides.

| Chart | Threshold | What it plots |
| --- | --- | --- |
| Co-Op Season Units P/L | 2+ settled Co-Op slips | Cumulative active-leg Units P/L vs. dashed 0u line, dots colored by Process vs. Outcome stamp. |
| Co-Op Skill vs. Chalk | 2+ qualified members | Actual Hit % vs. mean implied probability with dashed break-even diagonal and initials. |
| Co-Op Process vs. outcome | 2+ replay-graded decided slips | Parlay score (B/C cutpoint 73, letter midpoint fallback) vs. Won/Lost, with quadrant counts. |
| Versus Club vs. House | 2+ graded Versus matches | Cumulative score (+1 club cash, −1 House win) vs. dashed 0 line. |
| Pick-Em Weekly accuracy | 2+ graded weeks | Weekly group Win % vs. dashed 50% line. |
| Member Co-Op Leg Units P/L | 2+ decided legs | Cumulative flat-unit P/L across decided legs (+dec−1 on Won, −1 on Lost). |
| Member Versus Units P/L | 2+ entered Versus matches | Cumulative flat-unit P/L (1u per match) vs. dashed 0u line. |
| Member Pick-Em Weekly accuracy | 2+ graded weeks | Member's weekly Win % vs. dashed 50% line. |

### Point inspection

One delegated handler in `web/static/app.js` serves every chart card across page loads and HTMX swaps:

- **Touch and click:** Tapping or clicking a point pins its popover inside the card with title, details, and a
  same-origin View → link when present; tapping again closes it.
- **Hover and keyboard:** Fine-pointer hover previews; focus opens and Enter/Space toggles pinning (12 px touch ring).
- **Dismissal and clamping:** Outside clicks, Escape, and HTMX swaps close it; resizes clamp it inside the card.

## Weekly Club Recap

`GET /recap?week=` renders an on-demand summary via `record.Service.LoadWeeklyRecap` and `record.BuildWeeklyRecap`
across Co-Op slips (with [Sweat Autopsy](slips.md)), Versus matches, and Pick-Em results with zero metered spend or
personal wagers. Superlatives: **Weekly MVP** (Hit %, min 2 legs or `+120`), **Cardiologist's Nightmare** (won Co-Op dip
`<= 35%`), **Brutal Beat** (lost Co-Op peak `>= 50%`), **Terrorist of the Week** (most sole killers, shared on ties),
and **House Slayer** (highest-odds Versus winner vs. The House). **Share Recap** captures `#recap-share-card` with zero
wagers or admin controls via `data-share-card-image`. Slim `"Week N Recap →"` links show on `/groups/{id}/week` and
`/record` when settled weeks exist; foreign weeks return 404.

## Related

- [Pick-Em](pick-em.md): straight-up picks, kickoff lock, and auto-grading.
- [Slips](slips.md): auto-grading, manual overrides, votes, and wagers.
- [Groups](groups.md): how the active group scopes the Record Book.
- [Odds math](../reference/odds-math.md): `CombinedOdds`, `Payout`, `NetProfit`, `WagerPL`, and `Units`.
- [Routes](../reference/routes.md#record-book): `/record`, `/record/members/{id}`, and `/recap?week=`.
- [Database schema](../reference/schema.md): `slips`, `legs`, `leg_votes`, and `wagers` tables.
