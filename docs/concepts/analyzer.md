---
id: analyzer
title: Analyzer
type: concept
summary: How the plain-Go analyzer turns legs and markets into hit chance, price tags, the book's cut, a callout, sweat pacing, construction findings, and deterministic Quick Picks across slips, tray, board, research, and highlights.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, board, research, highlights, quick-picks, market, hold, odds, tone, slips, tray]
budget:
  max_lines: 380
  max_spans_per_100_lines: 70
  reason: Covers the review outputs including the book's cut and callout, the linter table, Quick Picks, and every surface that renders them in one concept doc.
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on a slip: hit chance, price value vs. the market, the book's cut and callout,
afternoon pacing, and conflicting legs. Every pick stays allowed.

`internal/analyzer`'s `GradeLeg`, `ReviewSlip`, and `Lint` are pure Go (no I/O, clock, network, or LLM). Slip surfaces
call `ReviewSlip` per request; board, Build, research, and highlights call `GradeLeg` and `Lint`.

```mermaid
flowchart LR
  Leg["Leg + Game"] --> Quote["MarketQuote: median implied, hold, book count"]
  Leg --> Key["Key-number check"]
  Quote --> HC["HitChance"]
  Quote --> VG["ValueGrade (PriceTag)"]
  Key --> VG
  HC --> LR["LegReport"]
  VG --> LR
  Legs["All slip legs"] --> Lint["Lint rules"]
  Kick["Game.Kickoff"] --> Pace["SweatPacing"]
  LR --> Review["SlipReview"]
  Lint --> Review
  Pace --> Review
  Review --> Panel["Slip panel, tray, board, research, highlights"]
```

`SlipReview` carries one `LegReport` per leg, `BookCut`, `Callout`, `BuildScore`, `SweatPacing`, and `LintFinding`
items. Web view models in `internal/web/review.go` only map fields to template slots and CSS classes. Every number and
sentence a pill, receipt, or banner shows comes from the analyzer, and a test keeps literal grading copy out of the
templates.

## Hit chance

`HitChance` is the chance a leg lands, plus the tint and payout lines its receipt shows. It wraps `ResolveFairRef`
(sharp, consensus, same-book two-way, or the one-way touchdown estimate) and falls back to the price's implied chance
when no reference matches. `FairProbResolver.HitChance` resolves one stored leg the same way, while combined and
replayed chances come from the analyzer's shared helpers (see [Odds math](../reference/odds-math.md)). A guard test
keeps raw implied-probability and de-vig helpers out of other packages except a reasoned allowlist.

- `Prob` is the fair reference's no-vig probability when one exists (`NoVig` is true), else the price's implied chance.
- `Percent` rounds to a whole percent. Below 0.5% reads `<1%`; above 99% reads `>99%`.
- `Band` picks one of four tints: `1` at 65% or more, `2` from 45% to 65%, `3` from 25% to 45%, and `4` below 25%. Band
  never appears as a word. It picks a tint and one summary line, such as "Usually hits. Pays like it." or "A real swing.
  This is where the fun is." No summary judges the pick.
- `PayoutMult` is the leg's decimal price. On a slip, `PayoutShare` is `ln(leg decimal) / ln(ticket decimal)`, and the
  receipt reads "Carries 31% of the ticket's payout." Off a slip the share is zero and the line hides.

Four spectrum tokens, `--chance-1` through `--chance-4` (with matching border and ink tokens), step from green to red
across every theme. They never reuse the grade, danger, warning, or positive palettes. A leg's chance does not change
when other legs join the slip; only its payout-share line does.

Every free chance badge explains itself. A free badge (outside a button, link, summary, label, form control, or another
disclosure) opens the shared term card with its kind's plain meaning and a "See how accurate these chances are" link to
calibration or the live docs, falling back to the glossary entry without script. A badge inside an acting control stays
plain. A receipt keeps its source, payout share, and payout multiple and adds a "What hit chance means" lead link plus
the calibration link. See [Inline term explainers](docs-hub.md#inline-term-explainers) for the shared card mechanics.

## Price tag

A leg with a price and a known market gets a Price tag (`Good Price`, `Fair Price`, or `Rip Off`). The score starts at
90 and sums measured rows only, so `Score == 90 + Σ Rows.Impact` still holds; the estimated hold row scores 0.

| Code | Row | Fires when | Impact |
| ---- | --- | ---------- | ------ |
| `chalk_tax` | Heavy chalk tax | American price heavier than −250 | −251…−300: −8, −301…−400: −15, −401…−600: −25, past −600: −40 |
| `hold_drag` | Hold drag | Measured two-way hold above 5% | −2 per point over, cap −25 |
| `hold_drag_est` | Hold drag | Estimated market baseline above 5% | 0 (info row) |
| `key_good_side` | Key number | Spread at −2.5, −6.5, +3.5, or +7.5 | +3 |
| `key_bad_hook` | Bad hook | Spread at −3.5, −7.5, +2.5, or +6.5 | −4 |
| `price_best` / `price_good` | Price vs. market | Leg implied 2+ / 1+ points below the median, with 3+ books | +4 / +2 |
| `price_short` / `price_poor` | Price vs. market | Leg implied 1+ / 2+ points above the median, with 3+ books | −2 / −5 |
| `price_thin` | Price vs. market | Fewer than 3 books priced the leg | 0 (info row) |

The tag follows the evidence, not a score cutpoint. `Rip Off` comes first and needs a material measured negative
(`chalk_tax`, `price_poor`, measured hold 3+ points over 5%, or two negatives). `Good Price` needs a positive measured
row (`price_best`, `price_good`, or `key_good_side`) and score 88+. Everything else is `Fair Price` (a nothing-measured
one says so); `Verdict` keys on the tag and largest moving row, never `hold_drag_est`, and `Facts()` lists up to three.

Win probability is not in the score: a fair `+250` prop priced better than the median gets `Good Price`, a `−500`
favorite gets `Rip Off` on chalk tax alone, and estimated high hold is only a note. No game, price, or `OTHER` market
means no tag.

Only `Good Price` and `Rip Off` wear a pill badge on a leg surface. `Fair Price` keeps its tag and slug for ranking,
filters, replay, reports, the grouped board, the Price-tag tables, the guide, and the glossary, but its badge is hidden.
Its verdict and rows move into the leg's Hit chance receipt under a plain "Price" heading with the guide link, so "no
market read yet" and the estimated-hold note stay one tap away. Live has no Hit chance receipt, so a fair leg shows
nothing there. An ungraded leg's receipt has no Price part. The research price label is blank for a fair leg while `+EV`
and `Low Vig` stay, and the highlights and Quick Picks help text says "no price problem" instead of naming the two tags.

### Price against the market

`MarketQuote` reads the same grouped odds as the sharp benchmarks and records the median raw implied chance across
traditional books, the median two-way hold at that line, and how many books priced the side. `BuildMarketQuotes` fills
`Game.Quotes` as `BuildSharpLineBenchmarks`' sibling. With 3+ books, the price rows compare the leg's exact selection
and line with the median; with fewer or no quote, `price_thin` appears and the price does not move the score.

Hold drag uses the measured two-way overround as `hold_drag`; without one, `hold_drag_est` notes the baseline (labeled
"(est.)") without moving the score or tag. See [Hold baselines](../reference/analyzer-rules.md#hold-baselines) for all
markets (4.5% game lines to 12% anytime TD).

## Book's cut and callout

Every priced leg carries a `LegCut` from the same measured or typical hold the vig stack uses. The ticket's `BookCut` is
`1 - Π(1 - leg.Share)`, floored at zero, and reports the book's share as dollars per hundred with up to three costliest
legs, a single `-110` comparison, and notes for guessed holds, unpriceable legs, and same-game legs. A sub-dollar cut
says the book keeps less than a dollar per hundred; `TicketHoldPct` equals the unfloored share. `Callout` picks at most
one problem in fixed order: first Red construction finding, then the worst Rip Off leg, then bloat. It carries a stable
code, short label, title, detail, and named leg IDs; a clean slip has the zero callout. Versus slips rebuild both
through `ForTicket` (built on `ForViewer`) from the viewer's own legs before and after reveal, dropping findings that
name another player's leg; Co-Op keeps the whole shared ticket.

## Build score

`BuildScore` is the hidden score that ranks suggestions. No surface shows it or a letter. It starts from the average
Value score of the graded legs and charges for bloat, a ticket hold above 25%, and each Red construction finding, then
floors at zero. `Scored` is false when no leg has a Price tag; `Bloat` records whether the bloat charge fired for
replay.

| Part | Rule | Impact |
| ---- | ---- | ------ |
| Leg average | Mean Price tag score of the graded legs, rounded | the mean |
| Bloat | 4 or more legs whose per-leg multiplier is under 1.55 | −3 per leg past 3, cap −15 |
| Vig stack | Ticket hold above 25% | −1 per 2 points over, rounded up, cap −10 |
| Construction conflicts | Each Red finding | −8 each, cap −20 |
| Floor | The sum lands below zero | lifts the total to 0 |

Bloat reads the legs' own prices and names the payout in standard legs: "7 legs for 3.8×. That pays like 2 standard
legs." Vig stack de-vigs each leg with its no-vig chance or baseline hold. Unpriced legs are left out of the average.

## Sweat pacing

`SweatPacing` groups legs by their Eastern kickoff window: Thursday `TNF`, Friday or Saturday `Sat`, Sunday before noon
`Intl`, noon to 3:59 PM `Early`, 4:00 to 6:59 PM `Late`, 7 PM or later `SNF`, Monday `MNF`, and any other day its short
weekday name. `Line` joins the windows in kickoff order, such as "3 Early · 2 Late · 1 SNF".

`Note` picks the first match: one or two legs outside Sunday while three or more sit on Sunday ("1 leg waits for Monday
night. Long sweat."), or three or more legs all in `Early` when the slip includes a game outside `Early` ("All eggs in
the 1 PM basket. Done by 4:30."). Otherwise it is empty. Pacing never moves a price tag, cut, or build score.

## Construction linter

`Lint` checks how the legs fit together. Each finding carries a code, severity, kind, short label, title, one-sentence
detail, and the legs it names; the detail never names players or owners. Findings sort Red, Yellow, Green, then Note,
and by first leg in slip order. Duplicates by code and leg set drop.

| Severity | Code | Fires when |
| -------- | ---- | ---------- |
| Red | `fav_spread_under` | Favorite spread at −6.5 or shorter plus the game total Under (folds into `total_contradiction` on the same Under) |
| Red | `dog_spread_fav_ml` | Underdog spread at +3.5 or shorter plus the opponent's moneyline |
| Red | `trailing_rb` | Underdog at +4.5 or longer, or +175+ moneyline, plus a same-team rushing Over |
| Red | `total_contradiction` | Total Under plus 2+ same-game legs that need points (folds in any favorite spread at −6.5 or shorter) |
| Red | `total_over_contradiction` | Total Over plus 2+ same-game passing, receiving, or team-total Unders (skips when `book_refuses` catches every team total) |
| Red | `blowout_passing` | Spread at −9.5 or shorter plus a same-team passing or receiving yards Over |
| Red | `book_refuses` | A combination DraftKings and FanDuel reject |
| Yellow | `pass_vs_rush` | Passing yards Over plus a different same-team player's rushing yards or attempts Over |
| Yellow | `dog_spread_fav_ml_middle` | Underdog spread above +3.5 plus the opponent's moneyline |
| Note | `one_game_pile` | 3+ legs in one game on a multi-game slate ("Everything in one game" when all legs sit there, else "Heavy on one game") |
| Note | `same_game_parlay` | 2 legs in one game on a multi-game slate (hands off to `one_game_pile` at 3+ legs) |
| Yellow | `td_cluster` | 2+ anytime TD bets on one team |
| Yellow | `receiver_cluster` | 2+ distinct same-team receivers' Overs with no QB passing Over on the slip |
| Yellow | `injured_player` | Pre-kickoff player leg whose player is listed Out, IR, or Doubtful (grouped per player) |
| Yellow | `weather_over` | Severe outdoor wind, gusts, rain, or freezing precip beside passing, receiving, kicking, or total Overs (grouped per game) |
| Yellow | `book_may_refuse` | A combination the books often restrict |
| Green | `pass_catch_stack` | Passing Over plus a same-team receiving Over |
| Green | `quiet_game_stack` | Passing Under plus a same-team receiving Under, folding in the game total Under when present |
| Green | `fav_rb_td` | Favorite at −2.5 or shorter, or −140 or shorter moneyline, plus a same-team runner's anytime TD |
| Green | `dog_passing_stack` | Underdog spread at +6.5 or longer plus a same-team passing or receiving yards Over |
| Green | `shootout_stack` | Passing Over, same-team receiving Over, and the game total Over |
| Green | `clock_drain_stack` | Favorite spread or moneyline, same-team rushing Over, and opponent's team total Under |

Red lowers the hidden build score; Yellow flags crowded, restricted, or pre-kickoff injury and weather heads-ups; Note
is a plain count of two or more legs in one game on a multi-game slate; Green marks legs that move together, with the
cut receipt's same-game note carrying the lower payout point. The linter skips `OTHER` legs, missing games, and started
games (`Game.Started`) for injuries and weather. Runners need a rushing prop or `RB` position. `CheckComboConflict`
stays unchanged for the board.

## What the slip panel shows

On open and pre-kickoff locked slips, the panel renders the slip review above the members' legs inside the header or
unified ticket card's summary strip. On live and settled slips, it renders the same compact strip below the game cards
or legs:

- **Leg row**: on open and pre-kickoff locked slips, a tinted hit-chance pill and, only when the Price tag earns a badge
  (`Good Price` or `Rip Off`), a Price pill. Each pill is a `<details>` toggle opening its receipt in place with no JS
  at 375 px; a fair leg's verdict and rows sit in its Hit chance receipt under the "Price" heading. Live and settled leg
  rows (including game-card rows) keep only the Price badge; [Live progress](slips.md#live-progress) says which chance
  sits beside each price.
- **Hit-chance staircase**: on open and pre-kickoff locked slips with 1+ priced legs, `BuildChanceBreakdown` powers a
  compact horizontal **Hit chance by legs** staircase (proportional bars, a current-leg marker, vig note or combined
  percent, and takeaway line). Live and settled slips omit it.
- **Slip summary**: one compact wrapping strip (`slip-review-tags`) for **Book's cut**, **Sweat pacing**, Note chips,
  and **Construction review** leg links, plus a callout row when one fires. The neutral cut chip opens a receipt with a
  100-wide bar labeled for screen readers, the headline, up to three costliest legs, the single -110 comparison, and
  notes. Note findings (`one_game_pile`, `same_game_parlay`) sit beside the cut as small neutral chips. Other findings
  and the callout use the `leg-link` disclosure: closed, it shows up to three overlapping compact leg pictures, the kind
  symbol, and the short label; opened, it shows the one-sentence detail (plus the callout title when it differs), each
  named leg with its owner, and a guide link. Rows sort Red, Yellow, Green, the callout counts toward the three visible
  rows, and the rest sit behind `+N more`. The first Red finding shown as the callout leaves the rows so it does not
  repeat, and each named leg row wears its loudest finding's kind symbol as a plain span. With no cut, callout, pacing,
  or finding, it hides.

Live slips show the Price badge and tag strip beneath game-card rows; they refresh on `slip-updated` and
`board-updated`.

## What the pick tray shows

The tray computes the same review for the viewer's ticket. A **How chance adds up** disclosure wraps the
**Hit chance by legs** staircase, vig note, and takeaway; each priced leg row shows its pills and receipts and its
loudest finding's kind symbol after the name. The old paragraph notes and straight-math line are gone: the cut receipt's
same-game note carries that point once, Note findings are chips beside the cut, and other findings and the callout are
the same `leg-link` rows as the slip panel, without the card wrapper. The tray keeps only rows that name one of the
viewer's legs; the cut and callout stay whole-ticket on Co-Op (a callout's opened leg list names the teammate's leg and
owner). Versus tickets scope the cut, callout, and findings to the viewer's own legs with `ForTicket`; Co-Op keeps the
whole shared ticket. Refreshes on `tray-updated` and `slip-updated`.

## Surfaces

Every picking surface reads the same analyzer structs. Board rows carry a `LegReport`; the pick board, Build screen,
featured shelf, research bet page, and hub highlights strip render `leg-review-pills` with tinted chance and, when
earned, a Price badge `<details>` open in place with no JavaScript. A fair leg's verdict and rows stay inside its chance
receipt. No other grading chip sits on a leg.

The board sorts, groups, and falls back to the Price tag and Value score. In
[Build and Research](slips.md#build-and-research), the inline preview (`GET /build/bet/preview`) carries a
**"Why this line is here"** thesis and neutral driver list built from cached SQLite data: recent form vs. the line, role
and usage (including same-position `Out` teammates), **Signal vs. noise** (recency-weighted actual vs. expected
opportunity and QB `CPOE` when 3+ `nflverse` weeks exist), injury status, matchup rank, and weather. The preview drops
Last-5 median rows when its mini player chart replaces them, Team offense when its head-to-head EPA matchup bars render,
and Injury report when its compact injury pills show. Those are facts, not scores; the detailed bet page omits the card.
On the research bet page, the fair edge is `HitChance.Prob` minus the best cached price's implied chance, shown only
with a real market reference (the same sharp, consensus, or two-way test `ComputeEV` uses).

The Record Book replays settled slips through `replay.Cache` and reads each slip's checked state, callout code, and book
cut share from `ReviewSlip` for Process vs. Outcome and history.

## Quick Picks and highlights

When the viewer has no legs on an editable slip with 2+ open slots, `board.BuildStarterBases`
(`internal/board/starter_bases.go`) builds up to 4 named **Quick Picks** from cached dual-book rows with no external API
calls. On the pick board and Build screen, the Week `featured-shelf` renders them as a compact horizontal carousel; the
hub's empty-slip strip renders the same styles through `/slips/{id}/highlights`. A single remaining slot falls back to
clean single-leg highlights on the hub, and once the viewer has legs **Best fits for this slip** takes over.

### Quick Picks

It scores each eligible row once with `analyzer.GradeLeg`, dropping alt, viewer-picked, `OTHER`, locked-out,
boost-floor-failing, already-on-slip, `Rip Off`, ungraded, Versus out-of-range, and Red-conflicting rows. Pools prefer
`Good Price` and widen to `Fair Price` only to fill a minimum length, never `Rip Off`. Bounded pools cover game lines
(key numbers first), best value across markets (anytime TD needs `Good Price`), each game, each kickoff window, and the
longshot Hit chance band (widening once when scarce).

| Style | Rule |
| ----- | ---- |
| **Clean Lines** | 2–3 leg tuple from the game-line pool (cross-game unless locked to one game), highest build score then lowest hold. |
| **Price Shopper** | 2–3 leg tuple from the best-value pool (cross-game unless locked), highest build score then +EV count and hold. |
| **Game-Script Stack** | Same-game 2–3 leg combo with one of the five analyzer Green stack findings and zero Red findings; adds the SGP-tax note. |
| **All-Day Sweat** | One leg per distinct kickoff window (target 3, fallback 2); skipped for single-game locks or fewer than 2 windows. |
| **Honest Longshot** | 2–3 leg tuple from the longshot band (cross-game unless locked), highest build score then combined decimal odds. |

Builders run in deterministic style order with a bounded search; a locked single-game shelf keeps Game-Script Stack
first so it survives the two-card cap. Co-Op `MaxLegs` caps added legs (a 1-slot view builds no multi-leg bases); Versus
`ExactLegs` sets exact length and checks per-leg and ticket Hit chance bounds; an active **Boost goal** raises minimum
length, filters minimum leg odds, locks SGP to one game or SGP+ across two, and checks `EvaluateBoostGoal`. A style is
dropped when it shares more than half its legs with an earlier kept base. `MaxBases` caps Quick Picks at 4 on the
Build/pick Week shelf and hub; the Game shelf loads up to 2 same-game bases and keeps at most one Game-Script Stack
card. Each `StarterBase` carries its ticket-wide book's cut, combined odds and Hit chance over existing plus new legs,
tagline, optional pacing line, and SGP-tax note.

`Loader.LoadStarterBases` (`internal/board/loader.go`) memoizes unconstrained shelves by week, scoped and locked games,
home book, same-game flag, `MaxLegs`, and `MaxBases`, missing when `Store.OddsVersion()` advances or the earliest scoped
kickoff arrives. Requests with slip legs, `ExactLegs`, Versus bounds, an active Boost goal, or picked rows bypass the
cache. Pool caps, search bounds, and cache limits live in code comments in `internal/board/starter_bases.go` and
`loader.go`.

### Best fits, Finish my slip, and the hub strip

Card and layout rules live in [Slips](slips.md#the-pick-board) and the [hub](slips.md#the-hub).

`research.BuildBestFits` ranks cached candidates against the active slip: cross-game first, strict
**Positive expected value (+EV)** first when EV is at least 0.5% against a sharp, consensus, or two-way fair reference,
then honest low-vig and stats. It drops `Rip Off` and Red-conflicting picks. Each card's fit reason compares the book's
cut before and after the leg when the dollars change.

**Finish my slip** calls `board.OptimizeParlays` with the active **Safe / Balanced / Longshot** mode. The Game shelf's
same-game stack loads from `board.BuildStarterBases` with `SameGameOnly` and `LockedGameID` set to the open game. The
slip hub's lazy `GET /slips/{id}/highlights` strip uses `board.Suggestions` (`SelectHighlights`, or
`board.OptimizeParlays` with `legs=2..6`). A **Safe / Balanced / Longshot** toggle and the
**Auto | 2 | 3 | 4 | 5 | 6** leg-count bar stay on that hub strip via `?risk=&legs=`. With `legs` set,
`board.OptimizeParlays` returns only new legs for one-tap batch add (cross-game by default on multi-game slates, with a
2-leg fallback on a short slate), and an active **Boost goal** filters minimum leg odds, SGP shape, and minimum legs,
keeping only Red-conflict-free combos passing `board.EvaluateBoostGoal`.

- **Balanced** (default) prefers `Good Price`, widens to `Fair Price` to fill, never `Rip Off`, and builds 2- and 3-leg
  combos.
- **Safe** prefers `Good Price` at 55%+ Hit chance (widening to 45% and `Fair Price`, never heavy chalk), higher Hit
  first, 2-leg Auto caps.
- **Longshot** targets `Good Price` at 40% Hit chance or lower (widening below 50% and to `Fair Price`, never
  `Rip Off`), 2- and 3-leg combos.

## Post-game Process vs. Outcome

Once a slip settles, its pre-kickoff check and callout pair with the result on `/slips/{id}`, `/record`, and
`/record/members/{id}` to separate build quality from variance: a checked slip with nothing flagged yields **Clean Hit**
(Won) or **Tough Beat** (Lost), and a callout yields **Total Bailout** (Won) or **Book Donation** (Lost).
`ClassifyProcessResult` computes this 2×2 from leak-free checks and callouts the replay cache rebuilds from the odds
archive. Pushed, voided, pending, and unchecked entries stay unclassified.

## Slump heads-up

When a group hits 3+ consecutive settled losses in the current season (`WON`/`PUSH` resets), `BuildSlumpNudge` renders a
non-blocking banner above `#slip-highlights`. It reads trailing losing slips' replay check, callout, Red conflicts,
bloat, and high-hold legs from `replay.Cache` alongside stored leg counts to separate `Tough Beat` variance from fixable
issues, and offers **Try Safe highlights** when Safe mode is suggested.

## Offline calibration eval

`internal/eval` and `cmd/eval` audit the analyzer against archived pre-kickoff slates without touching live request
paths or external APIs. They load snapshots with `fetched_at < kickoff`, resolve one team and athlete ID per player name
from the pre-kickoff roster first and the game's home/away rows second (shared names stay apart), fold each name's rows
into one median-price canonical line per selection, and grade settled outcomes against final scores and archived ESPN
boxscores (`grader.GradeLeg`). The in-app [Market-Wide Eval](docs-hub.md#overview) screen (`/docs/market-eval`) serves
the precomputed nightly report cached in memory; sandbox computes the same report from seeded history.

Run `go run ./cmd/eval --db <path> [--season N] [--from-week N] [--to-week N] [--min-samples N]` against a read-only
copy (`db.OpenReadOnly`), adding `[--format text|json|snapshot] [--out <path>]`. `--format snapshot` emits the
precomputed `SnapshotPayload` artifact that `/docs/market-eval` and `EVAL_REPORT_FILE` read, `--out <path>` (requires
`--format snapshot`) writes it to a file instead of stdout, and `--print-version` prints `eval.SnapshotVersion` without
opening a database. The report includes:

- **Data coverage**: total/final games, pre-kickoff odds and boxscore counts, raw odds, canonical legs, and settled legs
  by market so partial archive coverage is never silent.
- **Hit-chance calibration**: expected vs. actual hit %, calibration error, and Brier score overall, by Hit-chance band,
  10% decile, and market family (`Game Lines`, `Yardage & Receptions`, `Anytime TD`).
- **Price tag payout efficiency**: decided legs, hit %, average hold %, average odds, flat-stake Units P/L, and ROI %
  for `Good Price`, `Fair Price`, and `Rip Off`.
- **Cut bands**: PCG-seeded 2–6 leg synthetic parlays (no duplicate or opposite-side legs) grouped by the ticket's book
  cut into four bands (`under $10`, `$10–19`, `$20–29`, `$30 and up`), reporting slips, hit %, average payout, ticket
  hold %, Units P/L, and ROI %.
- **Linter correlation**: empirical joint hit % vs. marginal `HitA * HitB` (fallback `P(A) * P(B)`) and directional lift
  for 2-leg same-game pairs triggering Red, Yellow, or Green `Lint` codes.
- **Pair correlation discovery**: one shrunk-lift estimate per same-game market-pair archetype meeting `--min-samples`
  (default `30`) and at least 20 games, with leave-one-game-out jackknife intervals and per-relationship shrinkage; Red
  conflicts and Green stacks are the estimates clearing zero, with predicted chance ranges and linter coverage.
- **Weekly policy backtesting**: closing-odds simulations across 2–3 leg builds (2-leg Safe, 3-leg Balanced/Longshot,
  Cross-game 2-leg, Green-stack, Red-conflict, Low-hold Game Lines, High-hold Props) and 4–6 leg builds (4/5/6-leg Safe,
  5-leg Balanced/Longshot/Low-hold Game Lines/High-hold Props, and 5-leg Green-stack Hybrid), with 4-leg Chalk Bloat as
  control, reporting hit %, payout, hold %, Units P/L, and ROI % by ticket size.
- **Ticket calibration**: PCG-seeded 2–6 leg same-game and cross-game practice tickets sampled per week and lean
  (`over`, `under`, `mixed`), comparing the product of leg chances with landed tickets and subtracting the cross-game
  gap for the same-game excess with leave-one-game-out intervals, plus predicted-chance buckets.

## Inputs

`GradeLeg` takes a leg, its game, and whether the game exists. `ReviewSlip` takes analyzer legs and a game map keyed by
ID. `LoadSlipSignals` loads games (kickoffs, quotes, weather, injuries, sharp lines) and player stats in batched SQLite
queries, failing soft when stale. Callers run `analyzerLegsForSlip` and `FillPositions` so runner rules see positions. A
missing game still yields a hit chance from its price with no Price tag.

## Tone

Pills, receipts, and banners read like a sharp friend's heads-up: short, specific, and funny. No row scolds the person.
Clear "+EV" badges appear only when offered odds beat a real market fair reference by at least 0.5%, paired with
plain-language explainers instead of lectures; bankroll and win-probability lectures stay out.

## Related

- [Analyzer rules](../reference/analyzer-rules.md): stable codes, points, and triggers for every price tag, cut,
  callout, pacing window, and lint finding.
- [Odds math](../reference/odds-math.md): de-vigging, combined odds, and implied probability.
- [Slips](slips.md): the legs, pick board, and research surfaces the review reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nflverse, and expected-opportunity signals come from.
