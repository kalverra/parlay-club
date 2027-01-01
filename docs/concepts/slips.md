---
id: slips
title: Slips
type: concept
summary: Shared parlay slips from slate to grading — scopes, deadlines, hub, per-leg pills, line movement, pick reasoning, construction review, live progress, Quick Picks, highlights, pick board, votes, wagers, and editing rules.
tags: [slips, weeks, legs, members, locking, grading, review, hit-chance, value, parlay, construction, pacing, results, activity, groups, games, quick-add, props, autocomplete, research, next-step, hub, pick-board, slate, drilldown, tabs, search, dock, tray, votes, voting, wagers, slate-scopes, deadlines, multi-slip, quick-picks, highlights, live-progress, docs, help-bubbles, pick-reasoning, conviction, line-movement]
budget:
  max_lines: 960
  max_spans_per_100_lines: 105
  reason: Covers the full slip lifecycle, slip modes and Versus parlays, the player market table, pick board with its alternate-line drawers, the exact-line binding rules for alternate and multi-TD legs, pick reasoning, Quick Picks, cleanest-build and best-fit highlights, voting, research, the cut/callout and leg-link review, wagers, multi-slip rules, manage/delete tiers, the post-commit live and push seams, and the profit-boost goal bar and wager prefill in one concept doc.
---

# Slips

## Overview

```mermaid
flowchart LR
  Week["Week & Slate Scope"] --> Hub["Slip Hub (GET /slips/{id})"]
  Hub -->|"Pick step + Open slots"| Highlights["Hub Quick Picks / Best fits"]
  Hub -->|"Primary action"| Pick["Pick Board (/slips/{id}/pick)"]
  Pick -->|"Game card + detail"| GameHighlights["Featured shelf (Quick Picks / Best fits)"]
  Highlights -->|"+ Add / Batch"| Hub
  GameHighlights -->|"+ Add / Batch"| Pick
  Pick -->|"All legs picked"| Lock["Finalize -> Export & Placed -> Grade"]
```

A group builds shared parlays for each week. A **week** is an ESPN NFL week: a season, a season type (regular or
postseason), and a week number. Its id is `season*1000 + season_type*100 + week_num`, so Week 9 of the 2026 regular
season is `2026209`.

A **slip** is one shared parlay inside a group and a week. Every slip has a **slate scope** (`thursday`, `sunday_main`,
`weekend`, or `full_week`) that isolates its games and deadline. A week usually has one slip, but a group can make more,
and a person can belong to several in the same week. The app tracks the picks. Each person places the bet at their own
book with their own stake, and no money passes through the app.

## The hub

`GET /slips/{id}` is the hub. Open slips use one hairline-divided ticket card inside `#slip-panel`: a compact header
(title, scope badge, Share, `⋯` overflow for single-slip `+ New slip` and Manage, one subtitle line with combined odds,
hit chance, and pick count, plus the wrapping tag strip for **Book's cut**, **Sweat pacing**, and
**Construction review** flags with any callout on its own line), a slim inline Next action strip (title, deadline,
primary action, and nudge buttons), member sections with ungraded `PENDING` pills hidden, and the **Hit chance by legs**
staircase in the footer when priced legs exist (horizontal proportional bars, current-leg marker, vig note, and
takeaway). Slump nudges and `#slip-highlights` sit below the ticket card; open slips omit the `OPEN` pill and
`Log wager` button, and graded slips place the same compact tag strip below the legs. Pre-kickoff locked slips (`export`
step) omit the banner and use one hairline-divided ticket card inside `#slip-panel`—header (title, status, scope badge,
`N legs · M members`, Share, overflow menu for Reopen, single-slip `+ New slip`, and Manage), summary strip (combined
odds plus the same shared compact tag strip), game-grouped legs with shared line-movement badges (neutral,
`Better now`/`Worse now`, or `In your favor`/`Against you` with a tap-to-open price-and-Hit-chance detail) and
underlined `Research` controls (omitting pre-kickoff PENDING and cross-slip + Add pills), the collapsed
**How these legs mix** disclosure and **Hit chance by legs** staircase card in the footer when applicable, and
`#slip-export`. Live and settled slips omit the staircase card. `<dialog id="wager-dialog">` holds **My wager**
(`slip-wager`) outside `#slip-shell` so refreshes keep inputs intact. Each leg has a chance pill with an in-place
receipt, and a Price pill shows only for `Good Price` or `Rip Off` (a `Fair Price` leg sits its verdict and rows inside
its chance receipt); `analyzer.ReviewSlip` produces the book's cut, callout, pacing, and **Construction review** flags
(see [Analyzer](analyzer.md#what-the-slip-panel-shows)). Open and pre-kickoff locked slips also carry an empty slot
below the legs that lazy-loads a collapsed **How these legs mix** disclosure from `GET /slips/{id}/pairs`: the strongest
linked same-game pairs show how often pairs like them landed together against multiplying, with a past-games sample and
a closing note that ticket chance and price still multiply the legs; the rest sit under `All N pairs`, empty with no
report or no shared game, and Versus reads only the viewer's own legs. Multiple slips in the active week show one
horizontal sibling pill switcher (`[data-sibling-switcher]`) with status summaries and a trailing `+ New slip` pill. In
`live`, `#slip-panel` switches to the Live layout while export and activity collapse below; `app.js` swaps the shell in
place when `data-live-mode` flips to keep SSE open. The bottom bar has three icon-plus-label tabs: Week, Live, and Build
(capped at five). Pick-Em and Record Book open as inner screens with a header back arrow to Week. The hub stays one
column; `?` bubbles open matching `/docs` sections with `?from=` (see
[Docs hub](docs-hub.md#help-bubbles)).

When the slip is editable in `pick`, `#slip-highlights` lazy-loads below the ticket card from
`GET /slips/{id}/highlights`, using cached SQLite odds with zero external API calls. An empty slip (no viewer legs) with
2+ open slots shows **Quick Picks**: up to 4 named starting parlays (`Clean Lines`, `Price Shopper`,
`Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`) built by `board.BuildStarterBases`/`Loader.LoadStarterBases`.
Each card shows style, tagline, book's cut, combined Hit chance and odds, `$10 profits $X` (or boosted preview),
optional pacing line, compact leg list with individual chances, and an optional SGP-tax note. **+ Add** batch-adds its
legs via `POST /slips/{id}/legs/batch`, never touching teammate picks; Co-Op open-slot caps, Versus per-leg and ticket
rules, and an active **Boost goal** constrain length and eligibility (a 1-slot empty slip falls back to clean single
legs). Once the viewer has legs, the strip becomes **"Best fits for this slip"**, scoring a 24-candidate pool with
`analyzer.Lint` and hiding combos; on multi-game slates cross-game legs rank ahead of same-game legs without promoting
Green stacks. A **Safe / Balanced / Longshot** toggle (defaulting to Balanced) and an **Auto | 2 | 3 | 4 | 5 | 6**
leg-count bar stay on the hub strip via `GET /slips/{id}/highlights?risk=&legs=` (see
[Quick Picks and highlights](analyzer.md#quick-picks-and-highlights)): an explicit `risk` or `legs` query on an empty
slip keeps the legacy Cleanest builds strip, and a target leg count (2–6) calls `board.OptimizeParlays` to build or
complete combos even with legs present, adding only missing legs via `POST /slips/{id}/legs/batch`; combo cards show one
combined price with its Hit chance (`implied` only as a fallback) and a fixed `$10 profits $X` preview. Auto balanced
mode hides when empty, non-default modes show an empty-mode note, and the strip hides once picking finishes.

`slips.NextStep` is pure over the slip, members, legs, week's games, viewer, and `now`, returning the step, legs still
needed, waiting names, next kickoff, and result; the hub banner and group cards share its label so they agree.

| Step       | When                                                       | Banner             | Primary action                                      |
| ---------- | ---------------------------------------------------------- | ------------------ | --------------------------------------------------- |
| `join`     | The viewer is in the group but not on the slip.            | Join this slip     | Adds the viewer through `POST /slips/{id}/members`. |
| `pick`     | The viewer has fewer legs than `legs_per_member`.          | Pick N more        | Opens `/slips/{id}/pick`.                           |
| `ready`    | Versus member has a complete valid entry before kickoff.   | Ready · Waiting for kickoff | Toggle Ready via `POST /slips/{id}/ready`. |
| `closed`   | The week's picks are over before the slip could finish.    | Picks are closed   | None; the slip stays visible.                       |
| `finalize` | Everyone has every leg and the slip is `OPEN`.             | Ready to finalize  | Posts `/slips/{id}/finalize`.                       |
| `waiting`  | The viewer has every leg and someone else does not.        | Waiting on {names} | Nudge {name} shares or copies the message.          |
| `export`   | The slip is `LOCKED` and no leg's game has started.        | Ready to place     | The unified card ends with the export footer.       |
| `live`     | The slip is `LOCKED` and at least one leg's game started.  | Live               | Track live progress on the slip.                    |
| `done`     | The slip is `GRADED`.                                      | Won, Lost, or Push | None.                                               |

A finalized (LOCKED), non-graded slip moves from export to live when at least one leg references a live, final, or
at/past-kickoff game in its scope; pre-kickoff and unlinked-only slips stay in export.

The deadline is the earliest upcoming game in the slip's slate scope, rendered as `Picks close for BUF @ MIA at <time>`
and formatted in the reader's zone by `app.js`. Scoping isolates deadlines: Thursday keeps Thursday kickoff, while
Sunday Main ignores it and uses the earliest Sunday game; a past week or game-less scope has none. Reopening a finalized
slip (`POST /slips/{id}/reopen`) sets it back to OPEN so members can edit picks; with every leg still present, the
banner shows Ready to finalize.

`closed` is the empty state when picking ends before the slip could be finalized. `slips.NextStep` checks only the
slip's slate scope: a Thursday slip closes at Thursday kickoff without full picks even while Sunday games stay open,
while Sunday Main stays open through Friday. The viewer sees `closed` when short of legs and every scoped game kicked
off, or when they have every leg and another member never finished. The banner then names who never finished and says
the slip cannot be finalized this week instead of offering a dead nudge; if someone still has open games, `waiting`
stays (noting picks remain editable until someone finalizes) and the nudge still works.

In `waiting` each still-picking person gets **Nudge**, which opens the share sheet or copies a message naming the slip,
sender-local close time, and absolute link; the server sends nothing, and no deadline drops the close time.

Opening a slip from another group switches the active group; a group member off the slip sees `join`, outsiders get 404.

## Sharing

Both normal and Live slip headers carry a **Share** button (`data-share-open`) opening `#slip-share-dialog`:

- **Share / copy link:** Shares the slip's `/s/{token}` perma-link via `navigator.share` or copies it to the clipboard.
- **Share / save card:** Captures `#slip-share-card` (`slip-share-view`) at 2x scale using `loadHtml2Canvas()` and
  shares the PNG via `navigator.share({ files })` (with PNG download fallback).

`EnsureSlipShareToken` lazily assigns each slip a stable 32-character hex `share_token`. `GET /s/{token}` renders
`share.html` outside session auth, group scoping, and `kickOnPage` with `Cache-Control: no-store`, mirroring **Live**
(cached progress and chances, no Refresh or SSE), **Settled** (result, **Process vs. Outcome**, leg outcomes), or
**Pre-live** (legs, pills, **Book's cut**, payout preview) while omitting navigation chrome, export, wagers, activity,
siblings, nudges, pick reasoning, and edit/vote controls. Before kickoff on a **Versus slip** it renders a redacted
lobby card with only the rules summary, kickoff reveal time, and readiness counts—zero picks exposed until reveal, when
the full House-anchored leaderboard appears.

## Creating a slip

Opening a group's week (`GET /groups/{id}/week`) switches the active group, picks the first upcoming week from
`Store.UpcomingWeeks` (or `LatestWeek`), and runs `slips.EnsureWeekSlips` for active recurring schedules (skipping
schedules with no upcoming non-final game when games already exist; cold weeks create all). The page shows:

- **Spotlight slips:** Non-graded slips in `pick`, `finalize`, `join`, `waiting`, `export`, or `live`, or locked slips
  with an eligible live or upcoming game, sorted by urgency (`live` first) and deadline. Cards show a compact live bar
  and `Live X%` once live/settled, with a primary button ("Pick N more", "Watch live", or "Open slip").
- **Quiet state & overview:** Without spotlight slips, the hero shows "No active slip right now" and "+ Start a slip"
  (`/slips/new`) when there is no upcoming week, or "+ Build a slip" (`/slips/draft?week={id}`) on any group with an
  upcoming week; shared groups also keep "+ Start a slip" beside it, and the header keeps "+ New slip" beside "+ Build a
  slip". Anyone with an uncommitted draft that has picks sees a "Draft in progress" card with a "Resume draft" button,
  and solo groups link "Custom / recurring" under Recurring schedules to `/slips/new`. Below sit the record snapshot
  (`/record`), recent slips, recurring schedules, and members (`/groups`).

### Draft slips (Single-Player)

In any group, tapping **+ Build a slip** (`GET /slips/draft?week={id}`) lazily creates at most one `DRAFT` slip per
`(group_id, week_id, user_id)` with `slate_scope = full_week` and redirects straight to `/slips/{draftID}/pick` with no
upfront create form; the draft add routes (`POST /slips/draft/legs`, `POST /slips/draft/legs/batch`) also work in every
group. Drafts are private to their creator, reuse the full pick board, dock, tray, highlights, and analyzer review up to
20 legs with no push notifications, and stay hidden from reminders, Live, Record Book, recent slips, and share links
(`GET /slips/{id}` redirects to the pick board). From the tray, **Save slip** (`POST /slips/{id}/commit`) promotes the
draft into a real `LOCKED` Single-Player slip whose `legs_per_member` and custom `slip_games` scope are inferred from
its legs; the line under the button notes that saving locks the picks and that they can be reopened to edit.
**Clear all selections** or **Discard** (`POST /slips/{id}/discard`) deletes the draft, and `PruneSettledWeeks` cleans
up abandoned past-week drafts. The Build screen's Quick Picks can also start or fill a draft in one batch via
`POST /slips/draft/legs/batch`, which lazily creates or reuses the same `(group_id, week_id, user_id)` Draft and adds
the submitted legs within the 20-leg cap.

A member can create either a one-off slip or a recurring schedule at `/slips/new` (with optional `?week=`, `?mode=`, and
`?slate_scope=` or `?scope=`). `GET /slips/new` queries `Store.UpcomingWeeks` (`kickoff_utc > now`, soonest first) and
never shows past or completed weeks.

The create screen adapts to whether upcoming weeks and existing slips are present:

- **No upcoming weeks:** When `UpcomingWeeks` is empty, it displays *"No upcoming games are loaded yet"* and hides the
  form.
- **Empty week:** With an upcoming week and no slips yet, it reads *"Start {Week}'s slip"* and
  *"No slip for {Week} yet"*.
- **Existing-slip week:** When the target week already has at least one slip, it reads *"Add a slip for {Week}"* and
  *"Pick a mode, games or slate, legs per member, and who's in."*
- **Solo group:** A group with only the viewer adds *"It's just you for now"* and points at Groups for an invite.

A mode toggle switches between **One-off** (default) and **Recurring**:

- **One-off (`mode=one_off`):** Picks an upcoming week (switching weeks loads `GET /slips/new/games` via HTMX), shows
  dynamic weekday shortcut chips derived from that week's upcoming games in Eastern time (`All Sunday`, `All Thursday`,
  `All Monday`, `All Saturday`, `All Friday`, `All games`, `Clear`), pre-selects Sunday games when present (otherwise
  all upcoming games), and persists `SlateScopeCustom` with the selected `game_id` rows via
  `db.Store.CreateSlipWithGames`. Submitting zero games returns 422 (`ErrSlipGamesRequired`).
- **Recurring (`mode=recurring`):** Picks a repeating `slate_scope` (`ValidForSchedule`: `sunday_main`, `thursday`,
  `weekend`, `full_week`), creates a `GroupSlipSchedule`, runs `slips.EnsureWeekSlips` on the first upcoming week, and
  redirects to the materialized slip (or `/groups/{id}/week` if no matching game is upcoming).
- Name defaults to the week label, `Week 9`, then `Week 9 #2`. `legs_per_member` defaults to 2 and allows 1–5. Members
  default to the previous slip's members via `slips.CreateDefaults`.
- **Slip mode (`slip_mode`):** Multi-person groups pick **Co-Op** (default) or **Versus** (`coop` or `versus`) from
  side-by-side arcade mode tiles (CO-OP and VERSUS) whose active state is driven by `aria-pressed`. Solo groups hide the
  selector and always render Co-Op slips as **Single-Player**. Choosing **Versus** reveals rule presets and
  `chance_rule` / min / max inputs; recurring schedules store the same fields directly as `mode`.

## Slip modes and Versus slips

SQLite stores two modes on slips and recurring schedules: Co-Op (`coop`, one shared parlay) and Versus (`versus`, each
member builds a private ticket of the same length). `slips.EffectiveDisplayMode` derives **Single-Player** automatically
for presentation whenever a Co-Op slip belongs to a one-person group or has at most one member—it is never stored in
SQLite.

The three display modes share an arcade visual system across every site theme: Single-Player (1P) uses steel blue, Co-Op
(CO-OP, or CO in compact history logs) uses turf emerald, and Versus (VS) uses crimson ember. `web.ModePresentation`
maps each mode to its arcade code and accessible label, so week spotlight cards, slip headers, Live cards, and manage
headers carry a color-coded mode rail or banner with a mode emblem instead of a muted pill; the emblem's screen-reader
label carries the full mode name. Recent slips on the group week page render as a horizontal Match Log card with a
fixed-width emblem square (1P, CO, VS) and an outcome stamp (WON, LOST, PUSH, HOUSE, 1ST / N, or Closed); the Record
Book graded lists use the same rows (see [Record Book](record-book.md#graded-slips)).

- **Hit chance rules (`ValidateVersusLegs`):** Creators choose no limit (`none`), per-leg (`per_leg`), or whole-ticket
  (`ticket`) rules with optional inclusive 1–99% min/max bounds, or tap a preset (*Open*, *Coin-Flip Duel* 40–60% per
  leg, *No Heavy Chalk* ≤55% per leg, *Longshot Shootout* 5–20% ticket). Pick-time checks read cached odds via
  `analyzer.FairProbResolver` (falling back to `parlay.ImpliedProb`), store `legs.pick_hit_pct` so later line drift
  never invalidates earlier picks, and reject unpriced OTHER legs when a rule is active (`ErrVersusPricedPickRequired`).
  Per-leg checks every pick against the bounds; ticket allows intermediate legs and checks the combined product once the
  entry reaches `legs_per_member`.
- **Pre-reveal privacy and lobby:** Before `RevealTime` (the earliest kickoff in the slip's slate scope),
  `slips.LoadPicks`, `slips.LoadView`, and `slips.LoadViews` narrow a slip's legs to the viewer's own and keep raw
  opponent legs inside `internal/slips`. The hub, pick board, highlights, tray, dock, export, analyzer review, public
  share page (viewer 0), and research player lines all build from those `Picks` and `View` values. The research player
  sheet resolves a `leg_id` query through the same group check and `slips.LegVisible` guard before passing only that
  leg's market and line to `internal/research`. Opponents appear as mystery cards (picked count or Ready).
  `slips.LegVisible` guards every `/legs/{id}` route, so a hidden leg answers 404 like a missing ID. An open Versus slip
  with no week games loaded stays hidden. The activity feed hides opponent leg mutations while keeping joins and Ready
  updates (`filterVersusActivity`), and voting is disabled (`ErrVersusNoVotes`). Players with a complete valid entry can
  toggle **Ready** (`POST /slips/{id}/ready`), export their own ticket, and log a personal wager before kickoff; placed
  marks and edit clears act per member. On the pick board, per-leg rules badge out-of-range options (`?eligible=1` hides
  them) and tapping one opens the add chooser instead of dead-ending, and ticket rules display the live combined chance
  target in the dock and tray.
- **Kickoff reveal and auto-lock:** Once `IsVersusRevealed` is true (at or after kickoff reveal, or once the slip leaves
  open status), all edits and roster changes return `ErrVersusLocked`. Manual finalize and reopen are disabled
  (`ErrVersusNoManualLock`). `AutoLockVersusIfDue` runs idempotently on slip load, live refresh, and grading: if at
  least one member has a complete valid entry it locks the slip, marks auto-locked members ready, writes one system
  activity line, and reveals all entries together; with zero valid entries the slip stays open and reads closed.
  Incomplete members sit out unranked as **DNS**.
- **House leaderboard and grading:** `RankVersus` places **The House** permanently on live and settled leaderboards:
  cashers rank 1 through K by combined decimal odds descending, alive entries sit above The House during live play, The
  House takes rank K + 1 (1st whenever nobody cashes), pushes rank K + 2, and busted entries rank below by legs hit
  descending then combined decimal odds across hit legs, sharing ranks on exact ties (1, 2, 2, 4). Expandable player
  tickets default the viewer's own ticket open. `gradeVersusSlip` waits until every leg of every entered player is
  decided before grading the slip WON (any casher), PUSH (all pushed), or LOST (House won).

## Slate scopes

Every slip belongs to a **slate scope** (`internal/db/slips.go`):

| Scope | Value | Games included |
| ----- | ----- | -------------- |
| Thursday | `thursday` | Games kicking off on Thursday in Eastern time. |
| Sunday Main | `sunday_main` | Games kicking off on Sunday or Monday in Eastern time (default). |
| Weekend | `weekend` | Games kicking off on Saturday, Sunday, or Monday in Eastern time. |
| Full Week | `full_week` | Every game in the week. |
| Custom | `custom` | Explicit `slip_games` rows chosen at one-off creation (not allowed on recurring schedules). |

Scopes isolate deadlines and pick boundaries through `slips.FilterGamesForSlip`:

- **Deadlines:** `slips.NextStep` filters games with `FilterGamesForSlip` before finding the earliest upcoming kickoff.
  A Thursday game does not pull a Sunday Main or custom Sunday slip's deadline forward.
- **Picks:** A pick must belong to a game allowed by the slip's scope (or `slip_games` for `custom`). Adding a pick for
  an ineligible game returns `ErrGameOutsideScope`.
- **Closure:** Once all eligible games in a slip's scope kick off, an incomplete slip enters `closed`. Other slips in
  the same week stay open if their own games have not kicked off.

## Members

A slip has **members**: a subset of the group's users, guests included. `slip_members` pairs a slip with a person and
records `placed_at` once they mark a finalized slip as placed.

Members and `legs_per_member` can change only while the slip is `OPEN`. A member with legs cannot be removed until their
legs are deleted. Adding someone already on the slip changes nothing. A group member who is not on the slip can join it
themselves through the same add-member route while it is `OPEN`.

## Legs

A **leg** is one pick. It holds an owner, an optional game, a market, a team, an optional player, a side, an optional
line, American odds, and a display `selection` generated from those fields.

| Market         | Fields                         | Selection example                     |
| -------------- | ------------------------------ | ------------------------------------- |
| `SPREAD`       | team, line                     | `BUF -3.5`                            |
| `ML`           | team                           | `BUF ML`                              |
| `TOTAL`        | side (OVER/UNDER), line        | `BUF@MIA Over 47.5`                   |
| `TEAM_TOTAL`   | team, side, line               | `BUF Team Total Over 27.5`            |
| `PASS_YDS` / `PASS_TDS` | player, team, side, line | `Josh Allen Over 245.5 Pass Yds` |
| `PASS_ATT` / `PASS_COMP` | player, team, side, line | `Josh Allen Over 21.5 Pass Comp` |
| `PASS_INT` / `PASS_RUSH_YDS` | player, team, side, line | `Josh Allen Over 285.5 Pass + Rush Yds` |
| `RUSH_YDS` / `RUSH_ATT` / `RUSH_TDS` | player, team, side, line | `James Cook Over 64.5 Rush Yds` |
| `RUSH_REC_YDS` / `LONGEST_RUSH` | player, team, side, line | `James Cook Over 89.5 Rush + Rec Yds` |
| `REC_YDS` / `RECEPTIONS` / `REC_TDS` | player, team, side, line | `Khalil Shakir Over 52.5 Rec Yds` |
| `TARGETS` / `LONGEST_REC` | player, team, side, line | `Khalil Shakir Over 6.5 Targets` |
| `ANYTIME_TD` | player, team (side `YES`, opt. `line`/`is_alt`) | `James Cook Anytime TD` / `2+ TDs` |
| `KICKER_PTS` / `FG_MADE` / `XP_MADE` | player, team, side, line | `Tyler Bass Over 7.5 Kicking Pts` |
| `SACKS` / `SOLO_TACKLES` / `TACKLES_ASSISTS` | player, team, side, line | `Greg Rousseau Over 0.5 Sacks` |
| `OTHER`        | free-text selection, team opt. | whatever the user typed               |

- Team is the ESPN abbreviation of the team the leg is about. For `TOTAL`, team is empty.
- Odds default to -110 in the form. Quick-add pills prefill the price; the formulas are in
  [Odds math](../reference/odds-math.md).
- The game picker lists the week's games that have not kicked off and match the slip's slate scope. A current week
  requires a matching game; a past week lists every game and allows no game. `?game_id=` preselects one when a card
  opens the form.
- The leg form provides a `<datalist>` of player names for autocomplete, drawn from the week's rosters and prop boards.
  Saving a player market leg resolves the player's ESPN athlete ID and team automatically through player matching.
- A leg needs a game, except on a slip for a past week, where the game is optional and `OTHER` is the usual market.
- `OTHER` legs get no Price tag or construction finding, and grade by hand; a priced one still shows a chance pill.

The slip panel draws each leg as a row: a leading media badge when available, then the selection with an Over/Under
badge on totals and O/U props, the shared price-chance pair (the fair hit chance ahead of the American price, or
`52% implied` when it comes only from the raw price), a "Research &rarr;" link (to `/build/bet` for upcoming non-`OTHER`
legs, falling back to player or game research for kicked-off or `OTHER` legs), `+ Add` on open slips (opening the
eligible-slip chooser on other slips; omitted on pre-kickoff locked slips), the leg's chance pill, and the result. Rows
that already show a chance pill keep that pill as their one visible chance. The **chance pill** is the tinted chance to
hit; its receipt names the source, the band's summary, the leg's decimal payout, and its share of the ticket ("Carries
31% of the ticket's payout"). A **Price pill** shows only for `Good Price` or `Rip Off`, the two Price tags that earn a
badge, and its receipt lists the signed rows that moved it. A `Fair Price` leg has no pill; its verdict and rows sit
inside the chance receipt under a plain "Price" heading with the guide link, and an ungraded leg has no Price part. Each
pill is a `<details>` toggle, so both open in place with no JavaScript. A graded leg has no other grading chip. Every
leg row leads with the same identity picture (`leg-visual` in `web/templates/media.html`): a matched player shows a
portrait in a ring of their team color with the jersey number on it, a team leg shows that team's logo, and a `TOTAL`
leg shows paired away and home logos. A player with no stored portrait falls back to the team logo or initials, and an
unlinked leg stays plain text. Pick tray rows, Signals rows, and Record Book highlight cards use the same picture; a
finding row uses the compact `leg-visual`, with smaller pictures and no jersey number. `db.Store.CreateLeg` starts every
leg `PENDING` and treats odds 0 as -110.

When a slip has priced non-void legs, the slip view computes inline combined odds (using the parlay package's combined
odds, American conversion, and payout preview) and displays the combined price beside its combined fair hit chance
(`analyzer.CombineHitChances`, labeled `implied` when any leg fell back to a raw price) plus `$10 profits $X` (or the
viewer's latest wager stake on authenticated slips) in open and pre-kickoff locked slip headers—never behind a hover
tooltip. Public share pages always use `$10`, and live or settled headers omit the dollar preview. The formulas are in
[Odds math](../reference/odds-math.md).

### Pick reasoning

Owners can optionally add reasoning to their own leg before kickoff without slowing one-tap picking. A compact
**Add take** / **Edit take** button on the slip leg row or pick tray opens the `leg-reasoning` sheet
(`GET /legs/{id}/reasoning`, saved with `PUT /legs/{id}/reasoning`). The sheet always shows Vegas's Hit chance (labeled
`implied` when it comes only from the raw price) beside anchored confidence chips—`Pure vibes`, `Less likely -5% (47%)`,
`Same as Vegas (52%)`, `Slight +5% (57%)`, `Strong +10% (62%)`, or `Custom %` with a 1–99 slider—plus up to three reason
chips, one **Biggest risk?** chip, and an optional single-line 140-character take.

- **Saved Vegas number:** saving an estimate stores the server-resolved Vegas chance (`vegas_hit_pct`) in the same
  transaction, never trusting one posted in the form. Tier chips are recomputed from that fresh number (`Less likely` on
  a 3% Vegas leg saves 1%), while `Custom %` keeps the typed number. `Pure vibes` and `Clear` leave both percentages
  empty, re-saving refreshes both, and line drift changes neither. When Vegas's chance cannot be resolved, only
  `Pure vibes`, tags, and the take are offered.
- **Against-your-own-pick heads-up:** whenever the estimate is below Vegas's Hit chance, the sheet shows
  `Heads up: you give this 47%. Vegas says 52%. You're betting against yourself.` beside a normal **Save** and, only
  when the slip still allows removal, **Drop this leg**. Saving always works and the warning never suggests another bet.
- **Locking and preservation:** reasoning can be added or edited on `DRAFT`, `OPEN`, or pre-kickoff `LOCKED` slips and
  freezes permanently at the leg's kickoff; `GRADED` slips are rejected. Updates touch only the six reasoning columns,
  so votes and `placed_at` survive. A save publishes `slip:{id}` after commit and writes no activity entry. A canonical
  pick change in `UpdateLeg` clears all reasoning; odds-only or drift syncs keep it.
- **Display:** legs with reasoning show a compact row under the leg with an estimate badge (`You: 62%`, or `Adam: 62%`
  for a teammate, plus `+10 pts vs Vegas` when the gap is at least 3 points) or a `Pure vibes` badge, the reason and
  risk tags, and the quoted take; settled slips keep this receipt. The existing **Hit chance by legs** card adds one
  line, `Your estimates: 19% vs. Vegas 12%`, multiplying the viewer's saved estimates for their rated counting legs and
  market Hit chance for unrated and teammates' legs—no second calculator. Personal bankroll sizing also reads only the
  viewer's own legs' conviction, while teammates' legs keep market chance (see [Bankroll](bankroll.md#sizing)).
- **Privacy:** `GET`/`PUT /legs/{id}/reasoning` verify group membership, `slips.LegVisible`, and ownership, answering
  404 to team members who do not own the leg and to opponents on unrevealed Versus slips. Reasoning loads through
  `slips.LoadPicks`/`LoadView` like any other leg field, so opponents never see it before reveal, and `/s/{token}` share
  pages omit it entirely.

### Selection identity

`db.SameSelection` (`internal/db/odds.go`) defines when two selections are the same pick, ignoring sportsbook, `Line`,
price, and link:

- **Player props (`db.SamePlayer`):** Match on `GameID`, `MarketType`, and `Side`, plus ESPN `PlayerID` when both carry
  one, or normalized player name (`db.NormalizePlayerName`) with non-conflicting `Team` otherwise.
- **Game markets (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`):** Match on `GameID`, `MarketType`, `Team`, and `Side`.
- **Alternate & multi-TD legs (`is_alt = true`):** Bind strictly by `db.SameSelection` plus exact `db.SameLine` on the
  pick board, Player Lines, `db.MatchBookOdds`, and export; `syncUnplacedLegLines` skips `is_alt` legs, and `UpdateLeg`
  clears votes when switching rungs or `is_alt` status. Primary legs (`is_alt = false`) still track drift across primary
  (`!row.IsAlt`) rows.

The pick board (`board.Row.MatchesLeg`), sportsbook export matching and slip reference odds (`db.MatchBookOdds`), and
open-slip vote preservation all share this rule. `db.SameLineGroup` pairs sides of the same line or player market on the
pick board (`sameBoardLine`), and `db.MarketLabel`, `db.FormatSelection`, and `db.BuildLegSelection` provide the shared
market labels and selection text formatting across the pick board, slip leg forms, and research. After odds or prop
upserts commit, `syncUnplacedLegLines` updates the leg's line, selection, odds, and `original_line` for pre-kickoff
non-graded slips with no placed members when DraftKings and FanDuel agree or only one book quotes the market (clearing
`original_line` if the line reverts); once any member marks placed, kickoff begins, or books disagree, the row freezes
for live tracking and grading.

### Line movement

Every pre-kickoff primary (`is_alt = 0`) odds row that changes inside `Store.UpsertOdds` appends a deduplicated snapshot
to `odds_history`, and marking a slip placed (or saving a wager on a non-open slip) captures each member's placed quote
and Hit chance in `leg_placement_snapshots`; both tables prune with settled weeks. `analyzer.CompareQuote` and
`EvaluateMovement` are the single market- and perspective-aware seam: spreads prefer a higher line, Overs prefer a lower
line, Unders prefer a higher line, and price-only moves compare decimal payout with a 1.5-point implied-probability
noise floor (line moves need 0.5). Alternate legs compare exact-line price only and ignore mismatched lines, and `OTHER`
stays quiet.

Every badge renders through the shared `line-movement` partial, pairing each before and after price with its Hit chance
`%`. Unpicked board rows show a neutral `Opened → Now` shift, picked board rows and the tray show
`Better now`/`Worse now` for buying at the current quote, open and unplaced locked legs show `Saved → Now` (open slips
also include the first-seen opening quote), and placed legs compare the member's placement snapshot to the current
market (`In your favor`/`Against you`). Split-book line moves keep their `FD`/`DK` attribution on the badge, the locked
export card keeps its quiet count of lines moved since lock, and public `/s/{token}` pages omit per-member placement
snapshots so viewer `0` only ever sees the unplaced comparison.

## The pick board

The hub's pick step opens `GET /slips/{id}/pick`, a focused screen whose header back arrow points to the slip hub, with
no bottom bar. It is a game slate with the open game's picks beside it. On a phone the slate fills the screen and a game
opens a drilldown with an "All games" back link; at `lg` the slate and detail sit in a `22rem + 1fr` grid and scroll on
their own while the page body stays put. A fixed dock sits at the bottom on phones and flows under the two-pane board at
`lg`, so the picks stay in reach while the slate moves. On phones the dock has two states managed in the browser via
`sessionStorage`: full (tiles, stub, and cues) after a viewer pick changes, and slim (one line with chance, payout, and
"Open picks") once the viewer opens the tray, taps the grabber toggle, or waits eight quiet seconds. On phones the page
reserves the measured `.ui-pick-dock` root height above the bottom tab bar through `--dock-reserve` (with a two-row
fallback) so a slim dock returns space to the board and the last row is never hidden. On a page that also draws the
bottom tab bar (Build), the dock floats directly above the bar instead of on top of it; both read their height from the
shared `--tab-bar-h` token. The page sets `Page.Wide`, so the header, main, and dock widen to `max-w-6xl`, and carries
the slip's `data-live-url`, so it still opens one stream per page. The dock is only on this screen; the hub keeps its
panel and banner.

`internal/board` turns the week's stored odds into rows. It reads nothing itself. Before building rows and cards, the
pick board filters the week's games for the active slip using `slips.FilterGamesForSlip`. Games outside the slip's scope
are omitted from the slate, window chips, and detail drilldowns. `db.CurrentOdds` (applied by `Store.OddsForWeek` and
`Store.OddsForGame`) drops rows from older odds syncs at the storage seam, then `board.BuildDualBook` folds one primary
row per selection (keeping Grade view, highlights, optimizer, and the Build/pick board primary-only). Category and
Player views and Player Lines also tuck exact-line DK ∩ FD alternate ladders and 2+/3+ TDs in a drawer under each
player's primary row, with a picked-alt bar that stays visible when the drawer is closed (see
[the routes](../reference/routes.md#pick-board)). The board keeps only selections quoted by **both** DraftKings and
FanDuel so every pickable line is exportable on both books. Rather than averaging differing lines into a median, it
populates `DK` and `FD` quotes and sets `LinesDiffer` when their lines differ, using the viewer's `homeBook` (DraftKings
or FanDuel, defaulting to FanDuel when unset) for the primary line and price. When `LinesDiffer` is true, slate cards,
the pick tray, slip legs, Grade-view picks, and price highlights render an explicit DK vs. FD split-line badge ordered
with the viewer's `homeBook` first. The tray, legs, Grade-view picks, and highlights print each book price beside its
implied chance: the badge names each book with its logo and shows the compact price pair (percent beside price, with the
`implied` wording kept in the tooltip and the aria label) so one book stays on one line even in a narrow column. A slate
card's badge keeps the logos and lines only, with no price or chance. Pick-board rows stay lighter: each Over/Under
button carries the viewer's chosen (home) book's line beside its price, and the name column marks the other book with
its logo and line, with the full comparison in that note's tooltip. A game that has kicked off is left out and counted.
Each row carries its game, market, team, player, the roster athlete ID and position, side, line, price, display text, a
category, and a kickoff window, plus picked-leg drift fields (`PickedLine`, `PickedOdds`, `Drifted`, `BoardDriftNote`,
`TrayDriftNote`) when bound to a viewer leg.

`board.BuildSlate` (using `board.Slates`) shapes those rows into one card per game still ahead. It filters by the
kickoff window, orders cards by kickoff, resolves the open game, counts rows per kickoff window, flags games with lines
but no loaded props (`Unloaded`), and derives each card's spread, total, signal counts, and slate empty-state flags. A
game with no stored odds still gets a card, with no lines and no props. The prop count is every row outside the lines
category, so team totals count as props.

The slate leads with the kickoff-window chips. Window chips filter by Eastern-time kickoff (Thursday, Sunday morning
before noon, Sunday early before 4, Sunday late before 7, Sunday night, Monday); a Thursday- or Monday-night game that
lands on the next day in UTC still reads by its local Eastern day. A chip shows how many rows it covers and appears only
when it has rows. Each card shows paired away and home team logos beside the matchup and kickoff, then venue and
weather, then the spread and total as lines with no prices (with one lines-only DK/FD badge when the books differ, the
spread's when both split), and the prop count as text when props are loaded; the open game is highlighted. Cards are
links: a plain `href` to the full page and an `hx-get` that swaps `#pick-body` and pushes the full page URL. Beside the
card link sits a sibling footer with that game's non-zero `+EV` and `Promising Picks` counts, each its own plain link to
the Signals screen with `sig` and `gm` set that keeps the board's window, risk, build, and boost state; a zero count
renders nothing and `Good Price` never appears on a card. No card shows a moneyline, a price in parentheses, a
price-chance pair, a Price tag count, or a top-props line.

The pick board leads the week view with one compact, horizontally scrollable `featured-shelf` carousel with a `Hide` /
`Show` toggle. On an editable slip where the viewer has no legs and 2+ open slots remain, the shelf shows up to 4
**Quick Picks** (each named style with its tagline, book's cut, combined price-chance pair, per-leg chances, and one
**+ Add** that batch-posts `POST /slips/{id}/legs/batch` with `from=pick`). Once the viewer has legs, the Week shelf
shows an inline **Finish my slip** card when 2+ slots are open (Safe / Balanced / Longshot chips swap the shelf through
`GET /slips/{id}/pick/shelf?risk=...`) followed by top cross-game **Best fits** cards, each with a fit tag and reason,
price-chance pair, one **+ Add** (`POST /slips/{id}/legs` with `from=pick`), and a `Why?` disclosure loading
`GET /build/bet/preview`. On phones the Week shelf sits at the top of `#pick-slate`; on desktop it fills the right pane
when no game is open. Every add swaps `#pick-body` and fires `tray-updated` and `slip-updated` so the dock and tray
refresh. Signal chips (`+EV`, `Good Price`, `Promising Picks`) show unpicked counts and link to the Signals screen
(`GET /slips/{id}/pick/signals`), carrying the kickoff window, risk style, Build mode, and Boost goal without the open
game. The board always shows every game and ignores a retired `sig` param.

A card opens the detail: a pinned header with paired matchup logos, the matchup, kickoff, venue, a Research link, an
"All games" back link, and a horizontal category chip bar (All plus non-empty categories). Below the header, when the
slip is editable with open slots and the detail sits on the All view (no category filter), sits the single-game
`featured-shelf`: **Best fits in this game** (up to 4 conflict-free legs with `Why?` and `+ Add`) and at most one
**Same-game stack** card when a Green-lint stack exists, always carrying the SGP-tax note that books trim correlated
same-game payouts. Legs already picked never appear, and the open slip's legs come from every member, not just the
viewer. Then comes the **Group by** switcher (Category default, Player, Grade) and sort chips. The header and chips stay
below the top bar while rows scroll sideways on a phone with no visible scrollbar.

Category chips are All (default when `cat` is omitted or empty), Lines, Passing, Rushing, Receiving, TDs, Kicking, and
Defense. Team totals fold into Lines; a chip appears only when it has rows or is active, and its badge counts its rows.
Passing includes completions, attempts, interceptions, and pass+rush yards; Rushing adds longest rush, rush TDs, and
`RUSH_REC_YDS`; Receiving adds targets, longest reception, and rec TDs; Kicking adds FG and XP made; Defense holds
sacks, solo tackles, and tackles+assists. An unknown, kicked-off, or hidden game falls back to the slate instead of 404.

**Group by** (`?group=`) controls how the detail sections are built:

- **Category (default):** Collapsible sections per non-empty category (Lines shows game lines then team totals; prop
  categories cluster by player with portrait, position, and team logo). Paired Over/Under buttons each carry the priced
  book's line on their first row (`O 245.5`, `U 245.5`) above the chance pill and price, and the name column marks the
  other book with its code on phones and its logo from `640px`. A shared line lives in the buttons alone. Spread and
  moneyline cells show the team logo beside the line, and a team total or total row shows its logo(s) beside the label.
- **Player:** Combines all prop markets for each player onto one collapsible card, with a Game lines section.
- **Grade:** Buckets individual options into collapsible `Good Price`, `Fair Price`, `Rip Off`, and `Ungraded` sections
  (omitting empty buckets) sorted by score so Over and Under can land in different tiers.

The top two sections start open (or all sections when narrowed to a category); `app.js` preserves open section keys
across HTMX swaps and resets them when the game changes. Every gradable option carries the two
[review pills](analyzer.md#what-the-slip-panel-shows) with their receipts and a compact `"Research ▾"` `<details>`
disclosure outside the pick button and form, powered by `board.ScoreRows` and `analyzer.GradeLeg` over cached SQLite
signals with zero external API calls. Opening the disclosure lazy-loads `GET /build/bet/preview` on first tap (with a
full-width preview panel on phone screens and a link to `/build/bet`), falling back to a direct `"Research &rarr;"` link
when no preview URL is set. Option buttons show the price beside the Hit chance pill, with no separate implied line.

Sorts are Popular (default), Grade, Player, Odds, Line, and Matchup. `SortPopular` ranks game lines by visibility tier
(spread, total, moneyline, team total) and player props by cached player usage, market breadth, and line/price
prominence, breaking ties by grade and name. Grouping, category, and sort chips swap `#pick-detail` and out-of-band sync
the standalone hidden `#pick-state` block in the slate; pick forms and refresh buttons include `#pick-state`. Legacy
`?q=` parameters are ignored and dropped from URLs. The back link drops game, grouping, category, team, and sort, keeps
window and eligible, and swaps `#pick-body`. A live board signal refreshes detail and slate on their own URLs.

When open-slip legs are present, `internal/board` passes `BoardSignals` through `ApplySignals` to attach
`Row.ComboWarning` on options that conflict with the current slip.

Game selection replaces `#pick-body`, which can reset the slate's scroll. `app.js` saves the `scrollTop` of the
`[data-keep-scroll]` pane before an HTMX swap and restores it after. Times keep the existing contract: a `<time>`
element with a UTC ISO value, a neutral ET fallback from the server ("Mon 3:04 PM ET"), and the reader's local zone from
`app.js` after each swap.

`board.Row.MatchesLeg` matches each viewer leg by `db.SameSelection` (ignoring `Line`), so a picked leg stays bound to
its board row with remove and swap controls even if the consensus or home-book line moves after picking.

`board.Pair` is the one pairing rule, shared by the detail and every refreshed row (`board.LineGroupForLeg` applies
`BoardSignals`, pairs the game's rows, and locates the matching `LineGroup` via `LineGroup.HoldsLeg`). It folds rows
that share a line into one group: `SPREAD`, `ML`, and `TOTAL` key on the market alone so both sides stay together even
when DK and FD differ by half a point, `TEAM_TOTAL` keys on its market and team, and a player prop keys on its market
and canonical player. `board.LineKey` names that identity, so the row's element id and the update path agree. Options
come back in a fixed order, never in input order: away then home on a spread or moneyline, Over then Under on a total or
prop, and the single Yes on an anytime touchdown. A line with no stored price on one side keeps one option, and a line
with both sides picked, which the custom form can produce, paints both and lets either be removed.

Tapping a side of an unpicked line adds it (with `quick=1&from=board`), tapping a picked side removes it, and tapping
the other side of a picked line sends `PUT /legs/{id}` so the pair holds one leg instead of two (`UpdateLeg` enforces
owner, open slip, and kickoff). In Category and Player modes, add, update, and delete return the refreshed pair row with
pre-pick grade pills plus tray-updated, swapping only that row; a switch across lines also fires board-updated. In Grade
mode (where opposite sides can sit in different grade buckets), options use `from=detail` and return an out-of-band
`#pick-detail` swap plus tray-updated and slip-updated. At the limit, an unpicked option opens "Swap which pick?" for
unlocked legs. Outside-rules cells keep their badge and open the add chooser, and Signals and search rows with no direct
add (full slip or outside Versus rules) open the same chooser with the leg's fields.

When a saved non-`OTHER` leg's `Line` or `Odds` differ from the current board row (`board.Row.Drifted`),
`board.BuildDualBook` populates `BoardDriftNote` (`Slip ... · now ...`) and `TrayDriftNote` (`Now ...`); both the board
option and the pick tray render the shared `line-movement` badge with `Better now`/`Worse now` only when the quote
clears `analyzer.EvaluateMovement`'s noise thresholds, paired with a tap-to-open price-and-Hit-chance detail. While the
slip is `OPEN` and the leg is not kickoff-locked, a one-tap **Sync line** form (`PUT /legs/{id}` with `from=board` or
`from=tray`) updates the leg's `line`, `odds`, and regenerated `selection` text to match the board.

A game that has stored lines but no prop rows offers "Load them" on its slate card and again in its open detail: "Props
for BUF @ MIA aren't loaded yet." The button calls `GET /games/{id}/props?slip=` (`hx-swap="outerHTML"`,
`hx-disabled-elt="this"`), which kicks off `KickGameProps` in the background (credit floors and singleflight
deduplication) and swaps in an immediate "Loading props…" status fragment. Once the sync completes, `publishWeek` emits
`board-updated` over SSE so the body refreshes in place and the open game stays open. A week with no odds at all keeps
the one week-level "No lines" state instead of a button per game.

While the slip is `OPEN` and upcoming games remain in its slate scope, opening `/slips/{id}/pick` syncs stale week lines
via `SyncPickLines` (or `SyncPickGame` when an upcoming game is open), and selecting or refreshing an upcoming game in
`/pick/results` or `/pick/detail` syncs stale lines and props for that game via `SyncPickGame` (15m lines / 30m props on
game days; 2h otherwise). Once `sync_state` is fresh, filtering, sorting, and `board-updated` SSE reloads read SQLite
only and spend no credits. Search lives in the signed-in header's universal search overlay (`GET /search/results`):
opening it offers upcoming games, and typing groups Games, Players (offensive-first with nflverse aliases), and Lines,
each line paired with its Hit chance and an action that adds directly to the active editable slip or opens
`#bet-add-dialog` elsewhere. It reads only cached SQLite and board data, spending zero odds credits. A phone-first
"Refresh odds" button (`POST /slips/{id}/pick/refresh`) appears in the slate and detail header on `OPEN` slips with
upcoming games, calling `ForcePickRefresh` with a 2-minute cooldown and returning `#pick-body` (returning 422 on locked
slips). Locked or graded slips and `/pick/slate` refreshes trigger no odds syncs. See
[Data refresh](data-refresh.md).

The board has its own empty states. A week with no stored games says the slate has not synced. A week with games but no
odds says the lines have not synced, once, instead of offering "Load them" for every game. Once every game has kicked
off, it says picks are closed. A kickoff-window filter that leaves no cards names the active window and points back to
Any time. A category filter that leaves no rows names the active category inside the open game; a game with no rows says
its lines have not synced. When only some games have started, one line says how many are hidden.

The dock is one bar button: a capped three-column grid of leg tiles showing each visible ticket leg's short top label
(team or player last name), short line (`O 2.5`, `-2.5`, `ML`), and tinted per-leg Hit chance, with a `+N` overflow tile
past six legs, beside a stub with the whole ticket's combined price, Hit chance (`implied` only as a fallback), and
profit preview (e.g., `+264 · 31% · $10 profits $26.40`), plus heads-up dots, active boost rule chips, and any Versus
ticket target. Single-Player and Versus tickets cover only the viewer's own legs; a Co-Op ticket covers every visible
leg, and a teammate's tile shows their name on a dashed border. When teammates' legs are on the ticket and the viewer
also has legs, an effect line compares the ticket without yours to the whole ticket
(`Theirs 31% · +215 → with yours 3% · +2590`) on both the bar and the sheet. The tiles and hero span the whole Co-Op
ticket while the sheet's leg rows stay the viewer's own. Previews use the viewer's latest wager stake when positive, or
`$10` by default; an empty ticket shows "No picks yet" (or "Tap a line to start" on a draft) with no tiles or stub.
Tapping anywhere on the bar loads `GET /slips/{id}/tray` into a `dialog` sheet that opens header-less with the same
ticket's Hit chance, small combined price, live profit line, and client-side $5/$10/$25/$50 stake chips saved in
`sessionStorage`; the bar and the sheet read the same `TicketView` and stake hooks so a chip updates both. The sheet
also carries a configured bankroll's `Suggested: $X` chip and soft limit note ([Bankroll](bankroll.md)). A
**How chance adds up** disclosure wraps the **Hit chance by legs** staircase card with the ladder percents in its
summary; on a shared slip the disclosure marks that the ladder covers your own legs only. Each of the viewer's legs is a
`<details>` row whose summary holds only spans — an Over/Under badge when applicable, the name, one small kind symbol
for its loudest finding, line, odds, chance pill, and a Price badge only for `Good Price` or `Rip Off` — and opens a
detail holding the chance receipt (with a `Fair Price` leg's verdict and rows under its "Price" heading), a Price
receipt when the leg wears a badge, split-line badge, line-movement badge with the Sync line form, the take summary, and
Remove (or "Locked" after kickoff). No sentence or Rip Off verdict sits under the row: the pill already says `Rip Off`,
and the reason is in the callout or leg receipt. Below the legs sit progress ("1 of 2") and the same compact wrapping
tag strip (`slip-review-tags`) as the slip panel: the Book's cut chip and receipt, Note findings as small neutral chips
beside the cut, and leg-link rows for the callout and findings that name one of the viewer's legs, without the card
wrapper. The straight-math line is gone; the cut receipt's same-game note carries that point once. On Versus slips the
cut, callout, and findings cover only the viewer's own ticket. The sheet ends with "Done", "Back to slip" while waiting
on others, or "Review & finalize" at the limit. Both the dock (`GET /slips/{id}/pick/dock`) and tray watch
`tray-updated` and `slip-updated` so any leg change updates the count, the price, and the review without a reload. When
a **Boost goal** is active on the pick board (via the boost query params, or started from the solo
**+ Use a profit boost** link with `boost_open=1`), the dock, tray, and highlights include `#pick-state`, render live
pass/fail rule chips and boosted return previews, and note that sportsbooks price SGP odds lower than straight math. The
client mirrors book and boost % in sessionStorage keyed by slip ID (preserving it across Draft commit) and passes them
when opening `GET /slips/{id}/wagers/me`, prefilling **My wager** only when no wager is saved yet.

`GET /games` is a 303 to the active group's week, so old links still land somewhere useful. `GET /games/{id}/props`
without `?slip=` still renders the standalone prop partial for one game, with team totals and player props grouped under
each athlete (with player portrait) and links to game research and player research.

## Votes

Members can react to each other's picks with an up or down vote. The hub shows ▲ 2 ▼ 1 on a leg, highlights the viewer's
own vote, and makes the tallies tap targets while the slip is open. The owner of a leg sees the tally only, and once the
slip leaves open every leg is read-only: the buttons go and the tally stays.

`slips.Service.Vote` takes the leg, the member, and 1, -1, or 0 to clear. Only slip members vote (`ErrNotMember`), never
on their own pick (`ErrOwnVote`), and only while the slip is open (`ErrVotesClosed`). Kickoff does not close a vote, and
reopening sets the slip back to open so voting reopens. Voting the same value again changes nothing and publishes
nothing. A change publishes `slip:{id}` and writes no activity entry.

A changed pick loses its votes: `UpdateLeg` deletes them in the same transaction when the canonical selection changes
(game, market, team, canonical player, or side) or when an `OTHER` pick changes. Odds-only edits and board-synced line
or price updates on the same canonical selection (`db.SameSelection`) keep votes, because it is the same pick tracking
market drift. `DeleteLeg` clears them by cascade, and `RemoveMember` deletes the leaving member's votes on every leg of
the slip in its own transaction, so the tally drops with them and rejoining starts clean. Votes are kept after the week
for the Record Book.

## Build and Research

The **Build** tab (`GET /build`, `Page.Wide = true`) is the same game-first Pick Board shell as `GET /slips/{id}/pick`,
with the Build tab active and no back arrow. Its page read uses cached SQLite rows only, but it opens the same
pick-board live stream for an editable target slip, whose production pre-game odds tick calls `KickPickLines` every 60
seconds (see [Data refresh](data-refresh.md)). It resolves the viewer's target editable slip through `slips.LoadView` /
`slips.LoadViews` (preserving group and Versus privacy): a requested `?slip_id=`, the first editable open club slip, or
the viewer's Draft slip created lazily via `FindOrCreateDraftSlip` (or forced with `?draft=1`). A compact target-slip
switcher in the header switches slips through `/build?slip_id=...` and links `+ New draft` (`/build?draft=1`).
`pickState` carries build mode on HTMX partial requests so every swap, shelf add, boost control, search, and
`Hx-Push-Url` stays on `/build?slip_id=...` instead of jumping to `/slips/{id}/pick`; full-page URLs drop the internal
build flag.

Build mounts the same slate, detail, dock, tray sheet, boost bar, signal chips, and featured shelf described above.
Empty slips and slips with legs use the same Week shelf and Game shelf, with Quick Pick batch adds and single Best Fit
adds returning `#pick-body` and firing `tray-updated` and `slip-updated`. The old 3-tab Slip Builder, its
`#build-workbench` shell, the retired view/workbench/suggest routes, and the old full-page research template are gone.

**Tier 2 — Detailed bet view & sheets:** These cached-SQLite routes remain mounted:

- `GET /build/bet` and `GET /build/bet/preview` accept an optional line parameter (emitted for alt rows/legs, omitted on
  primary links so they survive drift) to plot exact-line L5 charts and filter book comparisons to that exact line. The
  bet page shows a unified top card (selection, Hit chance, FD vs. DK snapshot, Fair reference, `+ Add`), then either
  the player game log chart with an embedded condensed Shape & Usage summary (expected-vs-actual callout when the gap
  clears 10%) or the team recent L5 margin/total form chart, head-to-head EPA matchup, and compact conditions and key
  injuries, and a collapsed Book prices table at the bottom.
- `GET /build/legs/{id}/preview` renders a live-safe inline leg preview for live and settled slips, checking membership
  and `slips.LegVisible` before reading cached player or game data.
- Game research (`GET /build/games/{id}`) renders filtered injuries and prop player matches as the game fragment for
  HTMX or a full page with a back link on plain visits; its props route syncs one game on an explicit tap and returns
  that refreshed partial, and manual match saves swap the game sheet.
- Player research (`GET /build/players/{espnID}`) renders the game log chart with correlated trends and condensed Shape
  & Usage summary (L5 range bullet, expected-vs-actual callout, sparkline usage tiles), and the opponent-defense chart
  as a fragment for HTMX or a full page with a back link on plain visits. `?embedded=1` suppresses only the duplicate
  header on HTMX swaps inside `/build/bet`; plain visits always render the self-contained header.
- `GET /bets/add-sheet` renders the ordered add chooser: eligible open slips, then the viewer's own draft in any group
  (including `+ Start a draft`).

Logos and portraits fall back to initials or text. Team colors come from the ESPN scoreboard's `color` and
`alternateColor` fields, stored on `games` as `#rrggbb`; a missing color leaves the row on its theme ring.

## Live progress

Once a locked slip enters the `live` step—or while a `GRADED` slip still has active games (any leg's game is live, or
scheduled after another leg's game has started)—the app keeps the dedicated Live View active without spending paid odds
credits:

- **Dedicated Live view (`live` step and early-bust `GRADED` slips on `/slips/{id}`):**
  - **Layout and collapsed secondary controls:** `#slip-panel` (`data-live-mode="true"`) renders first, while export and
    activity collapse below inside "Bet details, export & wager". When `data-live-mode` flips, `app.js` swaps
    `#slip-shell` in place without a reload. Pre-kickoff locked slips mark `data-next-kickoff`; see
    [Live updates](live-updates.md#client-webstaticappjs).
  - **Compact Live header:** Shows the LIVE pill, slip title, scope badge, sibling switcher (when multiple slips exist),
    updated timestamp from `sync_state`, and Refresh button (`POST /slips/{id}/live/refresh`), omitting the pre-game
    Next banner and highlights strip.
  - **Parlay Live Hero & clean probabilities:** Shows the status badge (Live, Cashed, Busted, Push, or Scheduled),
    leg-count summary, `?` bubble to `#sys-live`, a 2-column **Before** vs. **Now** hit-chance box with delta badge, and
    a segmented parlay progress bar (one segment per counting leg: 100% for cashed/busted, clamped live progress, 0% for
    scheduled). A live slip's header keeps **Before** and **Now** as its only chances. A leg whose live pair is showing
    prints its price alone; a scheduled leg on a live slip has no pair yet and shows its pre-game chance beside its
    price; a finished leg whose live pair is gone shows its pre-game chance (`52% pre-game`, or `52% implied pre-game`
    when the replay cache is cold) so it cannot be read as a result. Long-form settle receipts are omitted on live and
    settled cards.
  - **Game-time ordering, quartered bars & notable plays:** Legs group by game and sort live, scheduled, then final by
    earliest kickoff (unlinked `OTHER` legs last). Each game card shows logos, matchup, localized kickoff `<time>`, live
    score, clock/quarter badge, and a 4-quarter (Q1–Q4, plus OT from period 5) progress bar with interactive
    notable-play marker dots (`progress.NotablePlaysForLegs`). Each dot and play row is colored by net parlay impact
    (`helps`, `hurts`, `mixed`, or `neutral`) across all matching legs on that game; hovering, focusing, or tapping a
    dot opens a viewport-clamped popover showing the clock, play text, and per-leg impact summaries (dismissed via
    outside tap or `Escape`). Up to 3 recent plays list below (most recent first), with overflow inside an "All N plays"
    `<details>`. Each leg shows an owner badge, grade menu, segmented prop/game bar, stat/clock label, and
    **Before → Now** hit-chance row.
  - **Segmented prop bars (`internal/progress`):** Counting props split into unit segments (1 for receptions, TDs, INTs,
    FG/XP made, sacks, tackles, and targets; 5 for rush attempts, pass comp/att, and longest rush/rec; 10 for rush/rec
    yards; 25/50 for pass and pass+rush yards; 3 for kicker points). Over fills left-to-right; Under fills as budget
    used (`on_track`, `trailing` above 75%, `lost` at/over line). Spread, ML, and 1+ TD use one bar; 2+/3+ TD split into
    2/3.
- **Settled and pre-live slips (`#slip-panel`):** When `LiveMode` is false (e.g., all games final on a `GRADED` slip),
  the top section condenses into a single header card (omitting `ui-next-card` and stale "Placed X of Y" metadata) with
  result/process badges, Before/Now chances, and the segmented parlay bar, plus slim progress strips on leg rows. Legs
  whose live pair is gone use the pre-game chance from the replay cache when present, else the raw price labeled
  `implied pre-game`; the header's combined price prints alone while Before/Now is its chance.
- **Group overview:** Spotlight cards rank `live` slips first ("Watch live"), showing a single-row progress bar, status
  badge, summary, and `Live X%`.
- **Cross-group Live page (`GET /live`):** Today board across joined groups over one SSE stream (`/live/events`; see
  [Live updates](live-updates.md)). A compact strip of links sorts active slips alive (live games, highest hit chance
  first) → upcoming → cashed → busted → settled, with a summary strip (`N alive · M busted · K cashed`) and `Alive only`
  toggle. Below the strip, one card per game those slips touch merges Co-Op, Single-Player, and the viewer's own
  revealed Versus legs by game ID (skipping unlinked legs), showing score, clock, quarter bar, each leg with its slip
  chip, owner badge, price chance, result pill, and live `Before → Now` chance, plus the most recent play that moved a
  leg. `WON` legs dim (`opacity-70`) inside active slips, and when no game is live a quiet line names the next kickoff
  and pending leg count above scheduled cards. `app.js` keeps `Alive only` (`sessionStorage`) and open research
  disclosures (`GET /build/legs/{id}/preview`, cached SQLite stats post-kickoff, `slips.LegVisible` returning 404 on
  hidden Versus legs) across `#live-panel` swaps. Pre-reveal Versus and pre-kickoff locked slips sit in Upcoming without
  exposing opponent picks; tapping any strip item or board leg opens `/slips/{id}` for the hero chart, Versus standings,
  and Sweat Autopsy.
- **Probability and early settlement (`internal/progress`):** `EvaluateLeg` and `EvaluateSlip` anchor each leg to
  `parlay.ImpliedProb` and update deterministically from ESPN scores/clock and `games.boxscore_json` (with delta and
  0.5% deadband trend). `PUSH`/`VOID` legs drop out, any lost leg sets parlay live chance to 0%, monotonic markets
  settle early on crossing the line, and yardage props stay live until final.
- **Live hit chance chart & leg sparklines:** Live and grading refreshes record deduplicated probability snapshots (at
  least 1% or state change, anchored to pre-game implied probability) with optional `event_note` causes from notable
  plays and leg settlements. When at least two slip snapshots exist, the hero renders a smooth 320x112 monotone cubic
  SVG curve with a gradient fill, midpoint gridline, inline `Pre XX%` and window-break labels, settlement/swing markers,
  a pulsing live endpoint halo, and 56x18 per-leg sparklines on live, settled, and share views. Dragging or hovering
  scrubs clock, hit chance, delta, and `event_note`; tapping a leg chip or sparkline overlays its dashed curve with an
  inline legend across 25-second HTMX swaps.
- **Sweat Autopsy (`progress.BuildSweatAutopsy`):** On settled `WON` or `LOST` Co-Op and Single-Player slips, the hub
  (`#slip-autopsy`), `#slip-share-card`, and public `/s/{token}` view render a compact post-game card below the hero
  header using the same `live_prob_snapshots` read. It shows the peak live Hit chance (`LOST`) or lowest survival dip
  (`WON`), the largest single probability swing and play note, and the deciding leg (`Sole killer`, `Clutch leg`, or
  `Legs missed`), with zero personal wagers or admin controls. On the hub, **Share Autopsy** captures
  `#slip-autopsy-share-card` via the shared `data-share-card-image` PNG handler. Without snapshots, peak/dip and swing
  rows hide and the card keeps the headline and deciding leg; `PUSH`, open, locked, and Versus slips omit it.

## Grading

Every leg carries a result: `PENDING`, `NEEDS_GRADING`, `WON`, `LOST`, `PUSH`, or `VOID`. New legs are `PENDING`. The
pre-kickoff read sits above results: each leg's chance pill and, when its tag is `Good Price` or `Rip Off`, its Price
pill (a `Fair Price` leg's verdict and rows sit in its chance receipt), plus the compact tag strip for the slip's
**Book's cut**, **Sweat pacing**, and **Construction review** flags and any callout, show the build, while the result
chip records what happened. On settled slips (`WON` or `LOST`) with a replayed pre-kickoff check, the header also stamps
a **Process vs. Outcome** badge (`Clean Hit`, `Tough Beat`, `Total Bailout`, or `Book Donation` via
`analyzer.ClassifyProcessResult` from whether a callout fired); see
[Analyzer](analyzer.md#what-the-slip-panel-shows).

A slip also says how its afternoon is shaped. `analyzer.SweatPacing` groups legs by Eastern kickoff window, and the
panel and tray print the line ("3 Early · 2 Late · 1 SNF") plus a note for a long wait or an all-in-1-PM build ("1 leg
waits for Monday night. Long sweat."). Pacing never moves a grade and hides when no leg has a kickoff.

The construction linter reads the whole shared slip. The panel shows every finding as a leg-link row — closed to its
compact leg pictures, kind symbol, and short label, opened to its one-sentence detail, named legs with owners, and guide
link — except the first Red finding when it becomes the conflict callout. Note findings (`one_game_pile`,
`same_game_parlay`) show as small chips beside the cut instead. Rows sort Red, Yellow, Green; the callout counts toward
the three visible rows, with the rest behind a `+N more` disclosure. Each named leg row carries one matching kind symbol
after its name. The tray shows only rows that name one of the viewer's legs, while the cut and callout stay whole-ticket
on Co-Op; findings render once per surface with no paragraph or per-leg repeat. Red findings lower the hidden build
score, and none block a pick ([Analyzer](analyzer.md#construction-linter)).

Any slip member can grade any leg, not just their own, at any time; finalizing or a kickoff does not stop a grade. The
result chip on each leg opens a menu of `PENDING`, `WON`, `LOST`, `PUSH`, and `VOID`. Each choice sends
`PUT /legs/{id}/result` with the upper-case result, and the refreshed panel shows the recomputed slip. Someone who is
not on the slip sees a plain chip and cannot grade.

`slips.Service.SetLegResult` (`internal/slips`) records the member's name in `graded_by`, writes "{name} set {selection}
to {result}" to the activity feed, and publishes `slip:{id}`. Grading a leg the same way again by the same member
changes nothing, so it writes no activity entry and publishes nothing. A later grade by any member overrides the earlier
one.

The slip result recomputes from every leg after each change:

- any leg `LOST` → `LOST` (a slip can bust before all its games end);
- else, any leg `PENDING` or `NEEDS_GRADING` → `PENDING`;
- else, every leg `PUSH` or `VOID` → `PUSH`;
- else → `WON`.

`PUSH` and `VOID` legs drop out of the slip's odds (see [Odds math](../reference/odds-math.md)) and count as neither a
hit nor a miss.

`OTHER` legs and any leg on a past-week slip normally grade by hand. For `FINAL` games, the lazy `grade` refresh source
evaluates `PENDING` legs with `grader.GradeLeg` (`internal/grader`, using stored game scores for game/team markets and
ESPN final box scores for player props via `db.IsPlayerMarket`, `db.StripPlayerTag`, and `db.NormalizePlayerName`) and
calls `slips.Service.AutoGradeLegs`.

- **Override-safe writes:** `AutoGradeLegs` updates only legs where `result = 'PENDING'`, records `graded_by = "auto"`,
  writes a system activity entry (`user_id = NULL`, `"Auto-graded ..."`), recomputes the slip result and status, and
  publishes `slip:{id}`. Manual overrides and prior `NEEDS_GRADING` marks are never overwritten on subsequent passes.
- **Unresolved legs (`NEEDS_GRADING`):** `OTHER` legs, missing scores or lines, and final games with an empty box score
  grade as `NEEDS_GRADING` (`graded_by = "auto"`), which keeps the slip `PENDING` until a member overrides them.
- **UI attribution and styling:** `LegView.GradedBy` formats `"auto"` as `"Auto"` and preserves member names. The chip
  label (`resultLabel`) renders `"Needs grading"` in amber (`border-amber-700 bg-amber-950 text-amber-300`) for
  `NEEDS_GRADING` and `"{RESULT} · {GradedBy}"` once graded. Every leg keeps the five-option override menu (`PENDING`,
  `WON`, `LOST`, `PUSH`, `VOID`).

The per-market rules are in [Product](../../plan/product.md), and the refresh pass is in
[Data refresh](data-refresh.md#auto-grading).

## Status and result

A slip's status is `OPEN`, `LOCKED`, or `GRADED`, and its result is `PENDING`, `WON`, `LOST`, or `PUSH`.

- New slips are `OPEN`.
- The status becomes `LOCKED` when any member finalizes the slip (once every member has `legs_per_member` legs).
- Reopening a `LOCKED` slip returns it to `OPEN`.
- The status becomes `GRADED` once the result is no longer `PENDING`.

## Editing and locking

The rules live in `slips.Service` (`internal/slips`). Each method checks them, writes the change and one activity entry
in one transaction, updates the slip's status, then publishes `slip:{id}`. The clock is injected through `now`, so
kickoff and locking stay testable.

The service holds two optional seams, both called only after the commit. `Publisher` is one method,
`Publish(topic string)`, and `*live.Hub` satisfies it; [Live updates](live-updates.md) covers the topics. `Notifier` is
one method, `Notify(ctx, Event)`, and `*push.Service` satisfies it when push is on. An `Event` carries the kind, the
slip, the actor (`0` for the auto grader), and the event's counts, selection, graded legs, or opened slips, but no
message text, so [Notifications](notifications.md#slip-events) owns the words and the recipients. It raises `legs_added`
from `AddLeg` or `AddLegs` unless the add completes every member's quota, in which case it raises `picks_complete`
instead; `slip_locked` when `Finalize` moves the slip to `LOCKED`; `slips_opened` from each creation path;
`slip_changed_after_placed` when a leg change clears prior `placed_at` marks; `leg_graded` when `SetLegResult` or
`AutoGradeLegs` settles legs as `WON` or `LOST`, carrying the new slip result when that grade moves the slip to
`GRADED`; and `slip_graded` from the grade that moves the slip to `GRADED`. A rolled-back transaction raises nothing.

1. Only slip members can add legs. A member can edit or delete only their own legs while the slip is `OPEN`. A
   non-member gets `ErrNotMember`, and someone else's leg gets `ErrNotOwner`.
2. A member can have at most `legs_per_member` legs. Adding past the limit returns `ErrLegLimit`.
3. A leg is **kickoff-locked** once `now >= game.kickoff_utc`. A kickoff-locked leg cannot be edited or deleted, and no
   leg can be added for a game that has kicked off. A leg's game must also match the slip's slate scope; picking a game
   outside the scope returns `ErrGameOutsideScope`. A leg without a game skips these checks.
4. **Finalize** (`Finalize`) moves an `OPEN` slip to `LOCKED` once every member has exactly `legs_per_member` legs (else
   `ErrLegsNotReady`), writing "{name} finalized the slip" and raising `slip_locked`. Finalizing an already-locked slip
   is a no-op.
5. **Reopen** (`Reopen`) is available to any member while the slip is `LOCKED` (else `ErrNotLocked`). It sets the status
   back to `OPEN` and writes "reopened by {name}" to the activity feed. Existing placed timestamps stay intact until a
   leg actually changes, so an accidental reopen followed by re-finalizing keeps placed marks. Kickoff locks still
   apply.
6. **Placed tracking** (`SetPlaced`) marks or unmarks the acting member's placed timestamp on a `LOCKED` or `GRADED`
   slip (else `ErrNotLocked`), publishing `slip:{id}` without an activity entry. Adding a leg, deleting a leg, or
   updating a leg's canonical selection (`!db.SameSelection` or `OTHER` change) on an `OPEN` slip clears every member's
   placed timestamp and raises `slip_changed_after_placed` for any other member who had placed.
7. **Manage slip (`GET /slips/{id}/manage`):** Any group member can rename a slip (`RenameSlip`,
   `POST /slips/{id}/rename`) at any status (`OPEN`, `LOCKED`, or `GRADED`). Members, `legs_per_member`, and
   `slate_scope` (`UpdateSlipSettings`, `POST /slips/{id}/settings`) can change only while the slip is `OPEN`, keeping
   existing legs intact: a new limit cannot drop below a member's leg count, a member with legs cannot be removed
   (`ErrMemberHasLegs`), and a scope change cannot drop a game that already has legs (`ErrScopeDropsLegs`). Active
   recurring group slips require acknowledging the group-impact warning (`TierHigh`).
8. **Deleting a slip (`DeleteSlip`, `POST /slips/{id}/delete`):** Any group member can delete a slip.
   `EvaluateManageImpact` classifies deletion as `TierLow` (single confirmation) for unused closed slips and throwaway
   `OPEN` one-off slips with no other members' legs, placed marks, or wagers, and `TierHigh` (Danger zone with
   blast-radius summary and case-insensitive typed slip-name check, else `ErrDeleteConfirmMismatch`) for recurring
   group, shared-active, `LOCKED`, live, and `GRADED` slips or slips with placed marks or wagers. Deleting a recurring
   slip records a `group_slip_schedule_skips` row so `EnsureWeekSlips` skips that week while generating future weeks
   normally; deleting a `GRADED` slip invalidates `ReplayCache` via `onGradeChange`.
9. Slips for past weeks skip rule 3, so history can be entered. A week counts as past once every game in it has kicked
   off (`db.WeekPast`), so a current week becomes history when its last game starts.
10. Every mutation writes one activity entry and publishes `slip:{id}` after it commits. An add reads "Adam added BUF
    ML", a finalize reads "Adam finalized the slip", a reopen reads "reopened by Adam", and a no-op writes nothing.
    Voting, `SetPlaced`, and `SetLegReasoning` publish a change without writing an activity entry.

The service returns typed errors so handlers can answer with a 422 and a short message.

| Error                    | Trigger                                                   | Message                                       |
| ------------------------ | --------------------------------------------------------- | --------------------------------------------- |
| `ErrNotMember`           | The actor is not on the slip.                             | you're not on this slip                       |
| `ErrNotOwner`            | The actor touches another member's leg.                   | that leg belongs to someone else              |
| `ErrLegLimit`            | The member already has `legs_per_member` legs.            | you've already added all your legs            |
| `ErrLegsPerMemberTooLow` | The new limit is below someone's leg count.               | a member already has more legs than that      |
| `ErrKickoffLocked`       | The game has kicked off.                                  | that game already kicked off                  |
| `ErrGameOutsideScope`    | The game is outside the slip's slate scope.               | that game is outside this slip's slate        |
| `ErrLegsNotReady`        | Finalize without every member having `legs_per_member`.   | everyone needs all their legs before finalizing |
| `ErrSlipNotOpen`         | A member, leg, settings/scope/limit (`UpdateSlipSettings` or `PATCH /slips/{id}`), or finalize on non-`OPEN` (`RenameSlip` stays allowed). | the slip is locked |
| `ErrNotLocked`           | Reopen on non-`LOCKED` or `SetPlaced` on `OPEN`.          | the slip is not finalized                     |
| `ErrMemberHasLegs`       | Remove a member who still has legs.                       | delete their legs first                       |
| `ErrScopeDropsLegs`      | Change slate scope or custom games dropping a game with legs. | remove legs from dropped games first      |
| `ErrDeleteConfirmMismatch` | `TierHigh` delete without matching typed slip name.     | type the slip name to confirm deletion        |
| `ErrOwnVote`             | The actor votes on their own leg.                         | you can't vote on your own pick               |
| `ErrVotesClosed`         | A vote after the slip left `OPEN`.                        | votes closed once the slip was finalized      |
| `ErrVoteInvalid`         | A value other than up, down, or clear.                    | vote must be up, down, or clear               |
| `ErrWagerStakeInvalid`   | Wager stake is not positive or finite.          | stake must be greater than $0            |
| `ErrWagerOddsInvalid`    | Wager odds are 0 or between -99 and 99.         | odds must be -100 or lower, or +100 or higher |
| `ErrWagerBoostInvalid`   | Wager boost is negative or non-finite.          | boost can't be negative                  |
| `ErrWagerProtectionFeeInvalid` | Wager protection fee is outside `[0, 100]` or non-finite. | protection fee must be between 0% and 100% |
| `ErrWagerBookTooLong`    | Wager sportsbook name exceeds 40 characters.    | book name must be 40 characters or fewer |
| `ErrVersusLocked`        | Any Versus edit, Ready toggle, or member change at/after kickoff reveal. | kickoff reveal has happened; edits are locked |
| `ErrVersusNoManualLock`  | `Finalize` or `Reopen` on a Versus slip. | versus slips lock automatically at kickoff |
| `ErrVersusNoVotes`       | Voting on a Versus slip. | voting is disabled on Versus slips |
| `ErrVersusNotReady`      | Marking Ready or placed on an open Versus slip without a valid complete entry. | finish all your valid picks before marking Ready |
| `ErrVersusOnly`          | `SetReady` on a non-Versus slip. | only Versus slips have a Ready toggle |
| `ErrVersusPricedPickRequired` | Unpriced `OTHER` leg when a Versus Hit chance rule is active. | this Versus slip needs a priced pick to check Hit chance |
| `ErrChanceOutOfRange`    | `per_leg` Versus pick falls outside configured bounds. | that pick's Hit chance is outside this Versus slip's rules |
| `ErrTicketChanceOutOfRange` | Completed `ticket` Versus entry falls outside configured bounds. | your ticket's combined Hit chance is outside this Versus slip's rules |

## Wagers

Each group member can log their placed bet via the **My wager** modal (`<dialog id="wager-dialog">`, rendering
`slip-wager` from `GET /slips/{id}/wagers/me`). Saved wagers live in `wagers` keyed by `(slip_id, user_id)`
(`internal/db/wagers.go`, `internal/slips/wagers.go`) and drive personal Dollar P/L in the Record Book.

- **How it opens:** Tapping `I placed it` (`POST /slips/{id}/placed`) when the member has no saved wager emits
  `wager-prompt`, which opens `#wager-dialog` with `?prompt=1` ("✓ Marked as placed" / "Log your wager for the Record
  Book?"). On locked, live, and graded slips, a compact `Log wager` (or `$10 @ +118 (46% implied) ✎` once saved) button
  opens the same dialog directly.
- **Who can log:** Any member of the slip's group can save, update (upsert), or clear their own wager at any time via
  `PUT` or `DELETE` `/slips/{id}/wagers/me`, whether or not they have legs on the slip and regardless of whether the
  slip is `OPEN`, `LOCKED`, or `GRADED`. Non-group members get a 404.
- **Validation and defaults:** `stake` must be finite and > 0, `price_unknown` stores `odds = 0` with
  `price_source = 'unknown'`, otherwise `odds` is required (`ErrWagerPriceMissing` when blank) and must be <= -100 or >=
  100, `boost` must be finite and >= 0 (default 0, with 1-tap 0%, 25%, 30%, 50% preset chips), `protection_fee` must be
  finite and in 0–100 (default 0; non-refundable in `parlay.WagerPL`), and `book` is optional (max 40 chars, with 1-tap
  FanDuel and DraftKings preset chips). With no saved wager on the slip, `slip-wager` prefills book from `?book=` when
  passed from an active **Boost goal** (otherwise the user's home book, falling back to their latest wager), stake from
  their latest wager, and boost from `?boost=` (otherwise 0), while leaving the odds input empty (labeled
  **Price before boost**) with a reference line showing straight combined math and its implied percent. Saved wagers are
  never overwritten by query prefill. Legacy rows saved before migration 0055 show a note and stay `legacy` until a
  different price is entered or **I don't know the price** is ticked.
- **Display and live updates:** Once saved, the form shows return (`parlay.Payout`) and net profit (`parlay.NetProfit`)
  (or `–` when `price_source = 'unknown'`, with trigger summary `"$10, price unknown"`), a Protected (+3%) pill and
  **Total cost** (`parlay.TotalOutlay`) when `protection_fee_pct > 0`, an SGP payout haircut receipt
  (`data-sgp-haircut`) with a profit-boost offset note when `price_source = 'book'`, a matching frozen baseline was
  captured at save time, the slip has 2+ counting legs in one game, and the entered odds trail straight math by at least
  2% (see [SGP haircut](../reference/odds-math.md#sgp-haircut)), and a Clear button (`DELETE /slips/{id}/wagers/me`). A
  configured bankroll also shows a `Suggested:` banner (falling back to the reference price when odds are blank or
  unknown) and soft heads-ups ([Bankroll](bankroll.md)); an unconfigured viewer sees a `/bankroll` setup link. Saving a
  wager on a `LOCKED` or `GRADED` slip via `SetWager` also marks the member placed if unset (`DeleteWager` leaves placed
  status untouched). Both `SetWager` and `DeleteWager` publish `slip:{id}` without an activity entry, and `PUT` and
  `DELETE` on `/slips/{id}/wagers/me` emit `slip-updated` and `wager-saved` so `#wager-dialog` closes and the
  placed/wager summary refreshes live.

## Several slips

A group can run several slips in the same week, either automatically through recurring schedules (such as a weekly
Thursday Slate slip and Sunday Slate slip) or as one-off slips.

When a week has multiple slips:

- **Group overview (`GET /groups/{id}/week`):** Renders a spotlight card for each active or upcoming slip in the week
  (ordered by urgency and earliest deadline) showing its name, scope badge (Thursday Slate, Sunday Slate, Weekend Slate,
  Full Week, or custom game count), next-step stub, reader-localized deadline, pick/placed progress, and primary action
  button, alongside "+ New slip" in the header.
- **Single sibling pill switcher (`GET /slips/{id}`):** Renders one horizontal pill bar above the unified card on open
  and pre-kickoff locked slips, and below the title in the header on live and graded slips, with links to each sibling
  slip, their status summary (`(Locked)`, `(1/2 Picks)`, `(Won)`), and `+ New slip` at the end. It updates live on
  `slip-updated`.
- **Groups home summary (`GET /`):** Evaluates `slips.NextStep` across every slip in the group's latest week and shows
  the highest-priority label: live > actionable viewer step (pick, finalize, join) > active progress (waiting, export)
  > closed > done, breaking ties by earliest upcoming deadline and then `SlipsForWeek` order.
- **Pick isolation:** Each slip isolates its own deadlines and available board games by its `slate_scope`.

## Related

- [Odds math](../reference/odds-math.md): conversions, combined odds, reference price, payout, and units.
- [Database schema](../reference/schema.md): the `weeks`, `slips`, `slip_members`, `legs`, and `activity` tables.
- [Routes](../reference/routes.md): endpoints for the pick board, slips, props, and research.
- [Data sources](../reference/data-sources.md): rosters, injuries, game logs, and player matching.
- [Groups](groups.md): how the active group scopes slips, and how membership works.
- [Product](../../plan/product.md): the auto-grading rules, the Record Book, and the screens.
