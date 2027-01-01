---
id: record-book
title: Record Book
type: concept
summary: How a group's Record Book builds all-time or single-season Co-Op, Versus, and Pick-Em standings, profiles, highlights, patterns, pick conviction, charts, and lazy history from SQLite without replaying on the main page.
tags: [record-book, record, leaderboard, streaks, units, wagers, parlay-terrorist, tags, member-history, grading, replay, seasons, periods, htmx, conviction, calibration]
budget:
  max_lines: 380
  reason: Covers period loading, cached-only grades, the follow-up fragment parts, the 14 tag rules, pick conviction, transparency, member history, and all three modes in one concept doc.
---

# Record Book

## Overview

```mermaid
flowchart LR
  DB[("SQLite: slips, legs, leg_votes, wagers, pickem_picks")] --> Svc["record.Service (internal/record)"]
  Replay["replay.Cache: GetCached on main pages, GetOrCompute in parts"] -. "fail-soft" .-> Svc
  Svc --> Build["Build, BuildProfile, BuildVersus, pickem.BuildRecord (pure core)"]
  Svc --> Charts["internal/record/charts.go (inline SVGs)"]
  Svc --> Conviction["internal/record/conviction.go (calibration, weekly gap, accuracy, rows, group comparison)"]
  Svc --> Outcome["analyzer.ClassifyProcessResult (checked + callout)"]
  Svc --> Web["internal/web/record.go"]
  Charts --> Web
  Web --> Board["GET /record"]
  Web --> Member["GET /record/members/{id}"]
  Web --> Parts["GET /record[/members/{id}]/parts/{part}"]
```

The Record Book (`GET /record`) turns a group's graded Co-Op slips for all time or one NFL season into a group page
with standings, highlights, charts, and lazy history. A **Co-Op | Versus | Pick-Em** toggle switches the same routes
to `?mode=versus` (Versus standings vs. The House) or `?mode=pickem` (straight-up Pick-Em standings). It opens from
Week's Group Record card and from each group card on `/groups` through `GET /groups/{id}/record`, which checks
membership, makes that group active, and 303-redirects to `/record`. `/record` keeps `TabRecord` (no bottom tab
highlighted) and its header back arrow returns to the active group's week page, or to `/groups` via `pc_trail` when
opened from a group card.

`record.Service` (`internal/record/service.go`) owns period loading, SQLite reads, cached-only grade lookups for main
pages, replaying lookups for follow-up parts, batched Pick-Em users, precomputed member profiles and history, slump
nudges, and single-slip Process vs. Outcome lookups. The web handler parses query params and formats reports into view
models and HTML fragments; pure helpers in `internal/record` stay database-, HTTP-, and clock-free. The settled slip
page (`GET /slips/{id}`) reads the same service for its Process vs. Outcome stamp and slump nudge.

## Period and group scope

Every query (`internal/db/record.go`) is scoped to the active group and a `record.Period` (an alias of `db.Period`):

- `?season=` omitted means **all time** (zero `Period`); a positive year selects that one NFL season. An invalid or
  non-positive `?season=` returns 400 Bad Request. The season picker lists **All time** first, then every season with a
  slip, newest first.
- Every Record Book link, form, chart point, mode switch, and part route carries the active mode and period. All-time
  week labels include the year (`2025 · Week 9`), and the group week snapshot links to its single named season.
- A period with nothing in the chosen mode keeps the picker and shows the existing empty message.
- Standings include every current member and anyone who authored a leg on a graded slip in that group and period, so
  departed members keep their historical stats.
- Pre-kickoff checks come from `replay.Cache` (`internal/replay`). `GetOrCompute` rebuilds each settled slip's games and
  archived odds, fills player positions, and calls `analyzer.ReviewSlip`. `RecordGrades.SlipSummaries` holds each slip's
  **checked** state, **callout** code, **book cut** share, and finding codes, while `RecordGrades.Legs` holds each
  priced leg's **Price tag** (`Good Price`, `Fair Price`, or `Rip Off`), the labels the slip showed before kickoff;
  Process vs. Outcome reads whether the slip was checked and whether its callout fired, transparency groups checked
  slips into four cut bands, and the Process vs. outcome matrix splits flagged from not-flagged slips. Replay also saves
  each leg's Hit chance (`HitChanceProb`, `NoVig`), so member bets, highlights, and worst beats keep the pre-game chance
  after odds are pruned; legs without a summary, including Versus history and a cold main-page cache, fall back to the
  stored price's implied chance labeled `implied` without waiting for replay. The group/season cache invalidates on
  settlement, `GRADED` slip deletion (`onGradeChange`), or sandbox reset; a failed or missing cache logs a warning and
  returns empty grades so non-grade stats and tags still render.

## Loading and follow-up parts

The main Record Book pages never replay archived odds. `record.Service.LoadSeason` reads only `replay.Cache.GetCached`
for every season in the period: cached seasons merge their grades; any cold season yields empty grades with
`GradesCold = true`. Non-replay tags and all totals, standings, highlights, and chart geometry still render at once;
neutral chart dots replace Process vs. Outcome colors.

- **Group and member grades:** `#record-graded` requests `GET /record/parts/graded` on load when cold; the fragment
  replays missing seasons with `LoadSeasonReplay` and returns standings plus out-of-band charts with every tag and dot
  color. `#record-member-graded` requests the member `graded` part for the full tag strip (Natural, Film Room God, and
  Glue Eater need replay). Like every part, a failed fragment leaves the page as it was.
- **Part routes:** `GET /record/parts/{part}` and `GET /record/members/{id}/parts/{part}` return HTML fragments for
  `graded`, `closest`, `report`, and `history` (`report` is group only). They take the same `mode`, `season`, and
  active-group checks as the full pages, answer 404 for an unknown part or a member outside the active group, and
  redirect a plain visit without HTMX (303) to the full page with the same mode and period.
- **Closest calls:** `GET /record[/members/{id}]/parts/closest` reads final box scores from the
  [response archive](archive.md) for the closeness score and for every highlight leg's final number. The group shows one
  call, a member three. The main pages read the archive only for the group's own best bet and worst beat, at most one
  box score each; every other highlight leg there shows the final score alone.
- **Grade report:** `GET /record/parts/report` loads replay grades and returns the **How the grades held up**
  transparency section, including the Process vs. outcome chart. It is group only.
- **History:** `GET /record/parts/history` and the member route return the mode's newest-first list in pages of 25
  (Co-Op slips, Versus matches, or Pick-Em weeks; member legs, matches, or weeks). `?offset=` skips rows already shown;
  **Show more** appends the next 25 rows through HTMX and swaps in the next offset link.

## Group page

`GET /record` lays out one period in a fixed order:

1. Heading naming the active mode and period, with the season picker and mode toggle.
2. Compact totals strip: Co-Op record, Units P/L, and longest win/loss streaks; Versus matches, group beat House, House
   wins, and total cashers; or Pick-Em group record, accuracy, weeks played, and pickers.
3. Standings: one compact row per member on phones, and the full table from `sm:` up.
4. Highlight cards: one best bet, one worst beat, and one closest call across all members. Each card names the bet, its
   price with its chance, and the final number that decided it (`BUF 24, MIA 17 · Won by 7`,
   `253 Pass Yds · Cleared by 2.5`), names its member, and links to its slip. Pick-Em shows its team highlights here
   instead.
5. Charts: Co-Op Season Units P/L, Skill vs. Chalk scatter, and Conviction vs. Vegas scatter, Versus Club vs. House, or
   Pick-Em weekly accuracy.
6. Closed **How the grades held up** (Co-Op only) and **Every slip** / **Every match** / **Every week** sections. Each
   `<details>` loads its part lazily on first open, starts with a loading line, and shows a short retry line if the
   request fails; the main page holds no transparency or history rows.

## Group totals and streaks

`record.Build` considers only `GRADED` slips with a WON, LOST, or PUSH result:

- **Group record and Units P/L:** Counts Wins, Losses, and Pushes, and sums
  `parlay.Units(slip.Result, parlay.CombinedOdds(activeLegs))` across graded slips using active leg odds (VOID/PUSH drop
  out), independent of personal wager odds.
- **Chronological streaks:** Slips are sorted by (Season, SeasonType, WeekNum, CreatedAt, ID). LongestWin/LongestLoss
  track consecutive WON/LOST runs across season boundaries; a PUSH resets both counters to 0.

## Member leaderboard

Every user with at least one leg on a graded slip in the period gets a row:

- **Hit% and qualification (`MinDecidedLegs = 6`):** HitPct is WON / (WON + LOST) * 100 once a member reaches 6 decided
  legs. Below 6 decided legs, HitPct renders "–" and the member sorts after all qualified members. Ordering is qualified
  first by HitPct descending, then WonLegs descending, DecidedLegs descending, Name ascending (case-insensitive), and
  UserID ascending.
- **Implied-odds lift (`ImpliedLift`):** Once a member reaches 6 decided legs with valid odds, `ImpliedLift` measures
  HitPct minus the mean sportsbook implied win probability across those legs (in percentage points).
- **Avg leg odds:** Arithmetic mean of `parlay.AmericanToDecimal` over WON, LOST, and PUSH legs (excluding VOID,
  PENDING, NEEDS_GRADING), converted via `parlay.DecimalToAmerican` and paired with its implied chance.
- **Parlay Terrorist:** Counts graded slips with Result == LOST where *exactly one* leg was LOST, credited to that leg's
  owner. Multi-loser slips do not count. Every member tied for the highest count (> 0) receives the Parlay Terrorist
  badge.
- **Personal Dollar P/L:** Sums net wager outcome via `parlay.WagerPL` across the member's logged wagers on graded
  slips, deducting any non-refundable `protection_fee_pct` surcharge (`WON` adds
  `parlay.NetProfit(stake, parlay.AmericanToDecimal(w.Odds), w.BoostPct, w.ProtectionFeePct)`, `LOST` subtracts `stake`
  plus the fee, and `PUSH` subtracts the non-refundable fee, or `0` when `0%`). A graded win logged as price unknown
  (`odds = 0`) contributes `$0` until the price is added, and increments `UnpricedWins` so the member card and group
  table note how many wins are waiting on their price. Members with zero logged wagers show "–", distinct from "$0.00".

On phones (below `sm:`), each member renders as a compact row; at `sm:` and wider, the leaderboard renders as a table.
Each member link carries the active mode and period, such as `/record/members/{id}?season=2025`.

## Member tags and clickable explanations

`internal/record/tags.go` evaluates 14 deterministic period tags (7 praise, 7 insult) from each leg's replayed Price
tag. Every tag requires both a minimum sample size and a clear performance threshold. Earned tags are ordered
deterministically: praise tags in catalog order, followed by insult tags with Parlay Terrorist first.

| Tag | Tone | Qualification rule |
| --- | --- | --- |
| Natural | Praise | Win >= 60.0% of 3+ decided `Rip Off` legs (min 3 wins) |
| Ball Knower | Praise | ImpliedLift >= +12.0 pts across 6+ decided legs with valid odds |
| Film Room God | Praise | Win >= 75.0% of 4+ decided legs that weren't a `Rip Off` |
| Sniper | Praise | Win >= 50.0% of 3+ decided +120 or longer legs (min 2 wins) |
| The Backpack | Praise | Hit >= 65.0% across 8+ decided legs with TerroristCount == 0 |
| Heater | Praise | Active consecutive decided leg win streak >= 5 (PUSH/VOID skipped) |
| Told You So | Praise | Win >= 60.0% of 3+ decided net-downvoted legs (min 2 wins) |
| Parlay Terrorist | Insult | Tied for group max TerroristCount > 0 (sole losing leg on lost slip) |
| Certified Donkey | Insult | ImpliedLift <= -12.0 pts across 6+ decided legs with valid odds |
| Glue Eater | Insult | Win <= 35.0% of 4+ decided legs that weren't a `Rip Off` |
| Vegas's Favorite Idiot | Insult | Win <= 20.0% of 4+ decided +120 or longer legs |
| Scared Money | Insult | Average leg odds <= -220 across 6+ decided legs |
| Stinker | Insult | Active consecutive decided leg loss streak >= 5 (PUSH/VOID skipped) |
| Fraud | Insult | Win <= 35.0% of 3+ decided net-upvoted legs |

Each tag is a clickable `<button type="button" data-tag-explain>` chip kept outside the profile link. Tapping opens the
shared `#tag-explain-dialog` sheet (`web/templates/partials.html`, `web/static/app.js`) with its tone, qualifying stats
(Explanation), and plain-English Rule.

## Member page and profile

`GET /record/members/{id}` (`web/templates/record_member.html`) drills into one member's period in a fixed order:

1. Name card with avatar, rank, group and mode/period, clickable tags (Co-Op), and **what stands out**.
2. Four numbers: Co-Op Legs, Hit %, Avg odds, Dollar P/L; Versus Crowns/Cashes, Legs hit, Units P/L, Dollar P/L; Pick-Em
   record, Win %, streak, weeks.
3. Co-Op/Versus highlights (best and worst bets, worst beats, closest calls), each showing the bet, its price with its
   chance, the final number that decided it, and a link to its slip; Pick-Em shows its team highlights (picked most,
   picked against most, best and worst) instead.
4. Co-Op/Versus **Teams and players** (ride-or-die, can't-stand, good luck, bad luck) and **Patterns** by bet type,
   favorite/underdog, over/under, kickoff window, and last 10 decided legs.
5. The member's units chart (Co-Op leg Units P/L, Versus match Units P/L, or Pick-Em weekly accuracy).
6. Co-Op and Versus **Pick conviction** calibration (see below); Pick-Em omits it.
7. Closed **Every leg** / **Every match** / **Every week** section that lazy-loads the member history part on open.

Highlights, tallies, patterns, and standouts count only decided legs, and Versus counts only valid entries. Every list
ties newest first, then leg ID.

| Highlight | Rule | Shown |
| --------- | ---- | ----- |
| Best bets | WON legs, longest odds first | 3 |
| Worst bets | LOST legs with minus odds, heaviest first | 3 |
| Worst beats | Live peak >= 50% first, then one-leg misses | 3 |
| Closest calls | Smallest gap to the line over market spread | 3 |
| Ride or die | Most legs backing a team, and a player | 3 each, 3+ legs |
| Can't stand | Most legs against a team, and a player | 3 each, 3+ legs |
| Good luck, bad luck | Winning and losing flat-unit P/L by team or player, any side | 2 each way, 3+ legs |

Worst beats use Co-Op slips the member had a leg on: slips with a recorded live peak of 50% or more come first, highest
peak first, the same bar as the recap's Brutal Beat; then slips with no usable live history that missed by exactly one
leg, most legs first. Versus uses the one-leg rule on the member's own ticket. A worst beat names the owner of the one
leg that missed, and no one when several missed.

**Backing and betting against:** a spread or moneyline backs its team and fades the opponent; a team total over backs
that team and its under fades it; game totals have no side; player over/yes backs the player and under/no fades them.
Players match by ESPN ID, then normalized name. Closest calls divide the gap between final number and line by the
market's normal spread, skipping pushes, touchdown scorers, free-text bets, legs with no game or line, and incomplete
box scores; a gap that disagrees with the saved result is skipped. Good and bad luck count a spread or moneyline for its
team only.

**Patterns** show record, hit %, and flat units; below `MinDecidedLegs` (6) a row shows its record with "–" for hit %.
**What stands out** picks up to two rows with 8+ decided legs that beat or trail their odds by 12 points or more, widest
first, each with a fixed sentence (for example "Thursday nights are not your friend: 2-9."). With none, the card says
"Nothing weird yet. Suspicious." Last-10 form never makes a standout.

## Pick conviction

A member's saved pick reasoning shows on `/record/members/{id}` for Co-Op and Versus. Co-Op reads the member's Co-Op
legs and Versus reads their Versus legs; the active period filter applies to both. Only legs whose owner saved both an
estimate (`est_hit_pct`) and Vegas's saved chance (`vegas_hit_pct`) enter the charts, and only decided (WON or LOST)
legs count. Pushes, voids, pending legs, unrated legs, and `Pure vibes` picks stay out, so the player and Vegas are
always judged on the same picks. Pure vibes still appears in the tier rows below the chart.

- **Calibration vs. Vegas:** the plot appears at 10 rated picks; before that the card says `4 of 10 rated picks so far`.
  The player's legs are grouped into the four Hit chance bands (`65%+`, `45–65%`, `25–45%`, `<25%`) by `est_hit_pct`,
  and Vegas's by `vegas_hit_pct`, so each band plots average chance (X) against actual hit rate (Y). The player is a
  solid accent line with filled dots; Vegas is a dashed muted line with hollow dots. A band with fewer than 5 picks
  draws faded and stays out of the connecting line. Dot popovers give the chance, hit rate, and pick count. The shared
  `calibration-axes` partial draws the same grid, diagonal, and axis labels as `/docs/market-eval`.
- **Summary line:** `You said 61%, Vegas said 52%, they hit 50%.` followed by `Vegas is closer so far.`,
  `You're closer so far.`, or `Too close to call.` when the two Brier scores are within `0.005`. Copying Vegas on every
  pick draws two identical lines.
- **Confidence by week:** one bar per week with a rated pick, drawn from a dashed zero line labeled `spot on`. Height is
  average player estimate minus actual hit rate, in points: up is too confident and down is not confident enough. A tick
  on each bar marks the same gap for Vegas. The axis is fixed at ±60, so clamped bars keep their true numbers in the
  popover, and weeks under 5 rated picks draw faded. The chart appears at 2 weeks and scrolls sideways past 12 bars on a
  phone. Popovers name the week, both averages, the hit rate, and the pick count.
- **Accuracy vs. Vegas:** a rolling trend of the latest 20 rated picks at a time. Each pick scores `(chance − result)²`
  for the player and Vegas, and each point plots Vegas's average minus the player's, so up is better than Vegas and zero
  is level. The chart appears at 20 rated picks; before that the card says `12 of 20 rated picks so far`. The Y axis
  labels only `better than Vegas` and `worse than Vegas`, and popovers translate the point into both averages and what
  hit. The caption judges only the latest window: `Last 20 picks: Vegas is still closer.`,
  `Ahead of Vegas over these 20 picks. That's too few to prove anything.`, or `Last 20 picks: Too close to call.` when
  the two Brier scores are within `0.005`.
- **By confidence and by reason:** rows show W-L, `Your avg`, `Vegas avg`, and `Actual` by confidence tier (`Strong`,
  `Slight`, `Same as Vegas`, `Less likely`, `Custom`, `Pure vibes`) and by reason tag with 2 or more decided legs.
  `Pure vibes` shows W-L and actual only because it has no estimate. Every chance is a percent.
- **Group comparison:** on the Co-Op `/record` page, when 2 or more members each have 5 or more rated decided legs, the
  **Conviction vs. Vegas** scatter sits beside **Skill vs. Chalk** (stacked on phones). Each member's solid dot sits at
  their average estimate and actual hit rate, joined by a faint line to a hollow dot at Vegas's average for the same
  picks. Popovers give both averages, the hit rate, and pick count, and dots link to the member's page. The period
  filter applies, and Versus and Pick-Em omit the chart.
- **Privacy:** the Record Book reads only settled legs, so unrevealed Versus picks never appear here, and public share
  links omit reasoning.

## How the grades held up

The closed Co-Op **How the grades held up** section appears when the period has graded legs. Opening it loads
`GET /record/parts/report`, which says there are no grades yet until replay grades exist.

- **Low-sample variance note:** Shown whenever the period has fewer than 10 replay-graded slips or fewer than 20 decided
  replay-graded legs, reminding the group that small samples swing.
- **By book’s cut:** Checked slips grouped into the four cut bands per $100 (under $10, $10–19, $20–29, $30 and up),
  showing slip count, W-L(-P) record, active-leg Units P/L, average cut %, and Process vs. Outcome counts (Clean Hit,
  Tough Beat, Total Bailout, Book Donation); unchecked slips stay out.
- **By Price tag (Good Price, Fair Price, Rip Off):** Decided leg count, W-L record, hit %, flat-unit Units P/L, ROI %,
  and average leg odds.
- **Hit-chance calibration:** Decided legs grouped into the four analyzer Hit-chance buckets (65%+, 45–65%, 25–45%,
  <25%), comparing average expected Hit chance against actual hit %.
- **Construction checks:** Compares settled slips that had Red linter warnings, clean builds (no Red warnings), and
  slips with Green stacks by slip count, record, and Units P/L.
- **Group scope link:** A footer note keeps the section scoped to **This group** and links to
  `/docs/market-eval?from=/record` for full-slate NFL market results.

## Graded slips

The closed **Every slip** section loads newest-first graded slips (`record.Service` reverses the oldest-first
`GradedSlipsForGroupPeriod` slice) in a divided arcade Match Log card. `GET /record/parts/history` serves the same list
in pages of 25 with an `?offset=` Show more link. Each row links to `/slips/{id}`:

- **Mode emblem, week, slip name, Units P/L, outcome stamp:** `1P`/`CO` square, week label, slip name, Units P/L, and
  `WON`/`LOST`/`PUSH`.
- **Book's cut chip** (`Cut ~$17`, omitted when the replayed slip is unchecked).
- **Process vs. Outcome stamp and summary** (`analyzer.ClassifyProcessResult` from the replay check, callout, and
  result, omitted for pushes or unchecked slips): Clean Hit *"Nothing flagged, and it paid."*; Tough Beat
  *"Nothing flagged, and it missed. Most parlays do."*; Total Bailout *"We flagged a problem, and it hit anyway."*; Book
  Donation *"We flagged a problem, and it missed."*

The member's closed **Every leg** section lazy-loads `GET /record/members/{id}/parts/history` and lists every leg the
member authored on graded slips in that period, newest week and slip first (Season DESC, SeasonType DESC, WeekNum DESC,
CreatedAt DESC, SlipID DESC, LegID ASC). Each card links to `/slips/{id}` with week, slip name and result, slip book cut
chip, Process vs. Outcome stamp, selection, market, odds with the leg's pre-game Hit chance, leg Price badge for
`Good Price` or `Rip Off` only (omitted when ungraded or `Fair Price`), net votes (when non-zero), a Sole killer badge
when it was the sole loser on a lost slip, and the leg result. Every visible price on the Record Book (legs, highlights,
worst beats, Versus history, and average odds) shows its chance beside it; average odds and the weekly recap use the
stored price's chance labeled `implied`. Member histories in all modes paginate at 25 rows; users outside
`RecordUsersForGroupPeriod` return 404.

## Versus mode (`?mode=versus`)

`?mode=versus` switches to graded Versus match standings from pure `record.BuildVersus` (`internal/record/versus.go`) on
top of `slips.RankVersus`. Toggles, part routes, and the season selector keep the active period and mode.

- **Strict Co-Op isolation:** Co-Op queries (`internal/db/record.go`, `internal/db/wagers.go`) and `internal/replay`
  filter to `mode = 'coop'`, so Versus slips never alter Co-Op W-L, Units P/L, Parlay Terrorist badges, tags, or slump
  nudges. Versus queries load only `mode = 'versus'` graded slips, legs, users, and wagers.
- **Group page:** totals show graded matches, rounds where the group beat **The House** (at least one casher), rounds
  **The House** won (1st place), and total cashers; standings rank by Crowns (1st), Cashes, flat Units P/L (`1u` per
  match), then Avg legs hit, also showing Podiums, matches, legs hit/total, and Dollar P/L (DNS ignored). Highlights
  show group best bet, worst beat, and closest call; **Every match** lists graded Versus slips newest first with rules
  summary, entered count, winner, podium pills, and `HOUSE`/`PUSH`/`1ST / N` stamps.
- **Member page:** the member name card, four Versus numbers, highlights, teams and players, patterns, Versus Units P/L
  chart, and closed **Every match** history show entered matches newest first with rank, `Beat The House` /
  `Lost to House` / `Push` pill, legs hit, combined odds, and individual leg results. Non-members return 404.

## Pick-Em mode (`?mode=pickem`)

`?mode=pickem` switches to straight-up Pick-Em standings from pure `pickem.BuildRecord` (`internal/pickem`).

- **Complete isolation:** Pick-Em reads only Pick-Em picks, games, and batched users (current members and departed
  pickers). It never alters parlay totals, Units P/L, Dollar P/L, tags, transparency, or charts, and slips never show in
  Pick-Em mode.
- **Group page:** totals show group accuracy and weeks played; standings rank by Win% (6+ decided picks to qualify,
  unqualified members below by wins) with current and longest streaks; team highlights show teams picked most, picked
  against most, and winning and losing pick records (3+ decided picks, pushes excluded); the weekly accuracy chart sits
  above the closed **Every week** breakdown, which highlights each week's top picker(s).
- **Member page:** the name card, four Pick-Em numbers, team highlights, weekly accuracy chart, and closed
  **Every week** history show graded picks newest week first with logos, final scores, picked team, and result pills;
  outsiders get 404.
- **Zero metered API spend:** Both Pick-Em Record Book views read SQLite only and never kick odds refreshes.

## Season charts and point inspection

Pure Go builders in `internal/record/charts.go` render inline SVG charts from the same reports with a fixed 320-wide
viewBox and semantic theme tokens, no JS library or API call. Above 40 points the full line still draws, but only the
high, low, and latest points are marked and can be tapped or focused.

| Chart | Threshold | What it plots |
| --- | --- | --- |
| Co-Op Season Units P/L | 2+ settled Co-Op slips | Cumulative active-leg Units P/L vs. dashed 0u line, dots colored by Process vs. Outcome stamp and popovers naming the slip’s cut chip (`Cut ~$17` / `Cut <$1`) when checked. |
| Co-Op Skill vs. Chalk | 2+ qualified members | Actual Hit % vs. mean implied probability with dashed break-even diagonal and initials. |
| Co-Op Process vs. outcome | 2+ checked decided slips | Flagged and not-flagged callout columns (position inside each column is the book’s cut) vs. Won/Lost, with quadrant counts; unchecked slips are hidden. |
| Versus Club vs. House | 2+ graded Versus matches | Cumulative score (+1 club cash, −1 House win) vs. dashed 0 line. |
| Pick-Em Weekly accuracy | 2+ graded weeks | Weekly group Win % vs. dashed 50% line. |
| Member Co-Op Leg Units P/L | 2+ decided legs | Cumulative flat-unit P/L across decided legs (+dec−1 on Won, −1 on Lost), with popovers naming the slip’s cut chip when checked. |
| Member Versus Units P/L | 2+ entered Versus matches | Cumulative flat-unit P/L (1u per match) vs. dashed 0u line. |
| Member Pick-Em Weekly accuracy | 2+ graded weeks | Member's weekly Win % vs. dashed 50% line. |
| Member Pick conviction calibration | 10+ rated decided legs | Player estimate vs. Vegas saved chance by Hit chance band, with faded thin bands (<5 picks) and a Brier comparison line. |
| Member Confidence by week | 2+ weeks with rated legs | Player estimate minus actual hit rate in points on a fixed ±60 axis, with a Vegas tick and faded weeks under 5 picks. |
| Member Accuracy vs. Vegas | 20+ rated decided legs | Rolling 20-pick average Brier score gap (Vegas minus player), with a latest-window caption. |
| Group Conviction vs. Vegas | 2+ members with 5+ rated decided legs each | Member average estimate vs. actual hit %, joined by a faint line to a hollow Vegas dot on the same picks, with initials and drill-down links. |

Charts hide when fewer than 2 qualifying points exist; with missing replay grades, Season Units P/L keeps neutral dots
while Process vs. outcome hides. One delegated handler in `web/static/app.js` serves every chart across loads and HTMX
swaps: tap/click pins a popover with title, details, and a same-origin View → link; hover previews; focus and
Enter/Space toggle pinning; outside clicks, Escape, and swaps close it; resizes clamp it inside the card.

## Weekly Club Recap

`GET /recap?week=` renders an on-demand summary via `record.Service.LoadWeeklyRecap` and `record.BuildWeeklyRecap`
across Co-Op slips (with [Sweat Autopsy](slips.md)), Versus matches, and Pick-Em results with zero metered spend or
personal wagers, and each Co-Op combined price and Versus winning price shows the stored price's implied chance.
Superlatives: **Weekly MVP** (Hit %, min 2 legs or `+120`), **Cardiologist's Nightmare** (won Co-Op dip `<= 35%`),
**Brutal Beat** (lost Co-Op peak `>= 50%`), **Terrorist of the Week** (most sole killers, shared on ties), and
**House Slayer** (highest-odds Versus winner vs. The House). **Share Recap** captures `#recap-share-card` with zero
wagers or admin controls via `data-share-card-image`. Slim `"Week N Recap →"` links show on `/groups/{id}/week` and
`/record` when settled weeks exist; foreign weeks return 404.

## Related

- [Pick-Em](pick-em.md): straight-up picks, kickoff lock, and auto-grading.
- [Slips](slips.md): auto-grading, manual overrides, votes, and wagers.
- [Groups](groups.md): how the active group scopes the Record Book.
- [Odds math](../reference/odds-math.md): `CombinedOdds`, `Payout`, `NetProfit`, `WagerPL`, and `Units`.
- [Routes](../reference/routes.md#record-book): `/record`, `/record/members/{id}`, the Record Book part routes, and
  `/recap?week=`.
- [Database schema](../reference/schema.md): `slips`, `legs`, `leg_votes`, and `wagers` tables.
