---
id: analyzer
title: Analyzer
type: concept
summary: How the plain-Go analyzer turns legs, markets, and kickoffs into hit chance, price tags, a Parlay grade, sweat pacing, a construction linter, and deterministic Quick Picks across the slip panel, tray, board, research, and highlights.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, board, research, highlights, quick-picks, market, hold, odds, tone, slips, tray]
budget:
  max_lines: 340
  max_spans_per_100_lines: 70
  reason: Covers the five review outputs, the linter table, Quick Picks, and every surface that renders them in one concept doc.
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on a slip: hit chance, price value vs. the market, ticket read, afternoon pacing,
and conflicting legs. Every pick stays allowed.

`internal/analyzer`'s `GradeLeg`, `ReviewSlip`, and `Lint` are pure Go (no I/O, clock, network, or LLM). The slip panel
and pick tray call `ReviewSlip` once per request over cached SQLite signals; the pick board, Build screen, featured
shelf, research bet page, and hub highlights strip call `GradeLeg` and `Lint` over the same rows.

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

`SlipReview` carries one `LegReport` per leg, `ParlayGrade`, `SweatPacing`, and `LintFinding` items. Web view models in
`internal/web/review.go` only map fields to template slots and CSS classes. Every number and sentence a pill, receipt,
or banner shows comes from the analyzer, and a test keeps literal grading copy out of the templates.

## Hit chance

`HitChance` is the chance a leg lands, plus the tint and payout lines its receipt shows. It wraps `ResolveFairRef`
(sharp, consensus, same-book two-way, or the one-way touchdown estimate) and falls back to the price's implied chance
when no reference matches. `FairProbResolver.HitChance` resolves one stored leg the same way, while combined and
replayed chances come from the analyzer's shared helpers (see [Odds math](../reference/odds-math.md)). A guard test
keeps raw implied-probability and de-vig helpers out of other packages except a reasoned allowlist.

- `Prob` is the fair reference's no-vig probability when one exists (`NoVig` is true), else the price's implied chance.
- `Percent` rounds to a whole percent. Below 1% reads `<1%`; above 99% reads `>99%`.
- `Band` picks one of four tints: `1` at 65% or more, `2` from 45% to 65%, `3` from 25% to 45%, and `4` below 25%. Band
  never appears as a word. It picks a tint and one summary line, such as "Usually hits. Pays like it." or "A real swing.
  This is where the fun is." No summary judges the pick.
- `PayoutMult` is the leg's decimal price. On a slip, `PayoutShare` is `ln(leg decimal) / ln(ticket decimal)`, and the
  receipt reads "Carries 31% of the ticket's payout." Off a slip the share is zero and the line hides.

Four spectrum tokens, `--chance-1` through `--chance-4` (with matching border and ink tokens), step from green to red
across every theme. They never reuse the grade, danger, warning, or positive palettes. A leg's chance does not change
when other legs join the slip; only its payout-share line does.

## Price tag

A leg with a price and a known market gets a Price tag (`Good Price`, `Fair Price`, or `Rip Off`), scored as
`90 + Σ Impact`. The worst case of every row together lands at 16, so no clamp is needed and a test holds
`Score == 90 + Σ Rows.Impact`.

| Code | Row | Fires when | Impact |
| ---- | --- | ---------- | ------ |
| `chalk_tax` | Heavy chalk tax | American price heavier than −250 | −251…−300: −8, −301…−400: −15, −401…−600: −25, past −600: −40 |
| `hold_drag` | Hold drag | Measured two-way hold, else the market baseline, above 5% | −2 per point over, cap −25 |
| `key_good_side` | Key number | Spread at −2.5, −6.5, +3.5, or +7.5 | +3 |
| `key_bad_hook` | Bad hook | Spread at −3.5, −7.5, +2.5, or +6.5 | −4 |
| `price_best` / `price_good` | Price vs. market | Leg implied 2+ / 1+ points below the median, with 3+ books | +4 / +2 |
| `price_short` / `price_poor` | Price vs. market | Leg implied 1+ / 2+ points above the median, with 3+ books | −2 / −5 |
| `price_thin` | Price vs. market | Fewer than 3 books priced the leg | 0 (info row) |

Price tags use three cutpoints: `Good Price` at 88–100, `Fair Price` at 85–87, and `Rip Off` at 84 or below. `Verdict`
comes from a Go table keyed by the tag and the row with the largest absolute impact, for example "Expensive insurance.
Pays almost nothing and can still sink you." for a chalk-tax `Rip Off`. `Facts()` returns up to three rows that moved
the score, largest first, or the informational row when none did; the receipt renders those.

Win probability is not in the score. A fair `+250` prop at ordinary hold gets `Good Price`, and a `−500` favorite gets
`Rip Off` on the chalk tax alone. The tag is standalone: it stays the same when the leg joins a slip, and the ticket's
own read lives in the Parlay grade. A leg with no game, no price, or an `OTHER` market gets no Price tag and shows no
tag pill.

### Price against the market

`MarketQuote` reads the same grouped odds as the sharp benchmarks and records the median raw implied chance across
traditional books, the median two-way hold at that line, and how many books priced the side. `BuildMarketQuotes` fills
`Game.Quotes` as `BuildSharpLineBenchmarks`' sibling, and the price rows look up the leg's exact selection and line:

- With 3 or more books, the leg's implied chance is compared with the median. Two or more points better is +4, one or
  more is +2, one or more worse is −2, two or more worse is −5.
- With fewer than 3 books, or no quote, the `price_thin` info row appears and the price does not move the score.

Hold drag uses the measured two-way overround, else a baseline (labeled "(est.)")—see
[Hold baselines](../reference/analyzer-rules.md#hold-baselines) for all markets (4.5% game lines to 12% anytime TD).

## Parlay grade

`ParlayGrade` scores the ticket from the average leg score. The first row carries the mean, so `Score == Σ Rows.Impact`
holds.

| Row | Rule | Impact |
| --- | ---- | ------ |
| Leg average | Mean Price tag score of the graded legs | the mean |
| Bloat | 4 or more legs whose per-leg multiplier is under 1.55 | −3 per leg past 3, cap −15 |
| Vig stack | Ticket hold above 25% | −1 per 2 points over, rounded up, cap −10 |
| Construction conflicts | Each Red finding | −8 each, cap −20; links to `#construction-review` |
| No price yet | A leg without a Price tag | 0 |
| Floor | The sum lands below zero | lifts the total to 0 |

Bloat reads the legs' own prices and names the payout in standard legs: "7 legs for 3.8×. That pays like 2 standard
legs." Vig stack de-vigs each leg with its no-vig chance or baseline hold and counts the legs at 8% hold or more.
Letters use the slip bands (`A` 85–100, `B` 73–84, `C` 60–72, `D` 48–59, `F` below 48). A slip with no graded legs gets
no Parlay letter; unpriced legs are counted and left out of the average.

## Sweat pacing

`SweatPacing` groups legs by their Eastern kickoff window: Thursday `TNF`, Friday or Saturday `Sat`, Sunday before noon
`Intl`, noon to 3:59 PM `Early`, 4:00 to 6:59 PM `Late`, 7 PM or later `SNF`, Monday `MNF`, and any other day its short
weekday name. `Line` joins the windows in kickoff order, such as "3 Early · 2 Late · 1 SNF".

`Note` picks the first match: one or two legs outside Sunday while three or more sit on Sunday ("1 leg waits for Monday
night. Long sweat."), or three or more legs all in `Early` when the slip includes a game outside `Early` ("All eggs in
the 1 PM basket. Done by 4:30."). Otherwise it is empty. Pacing never moves a grade.

## Construction linter

`Lint` checks how the legs fit together. Each finding carries a code, severity, title, detail, and the legs it names,
with owners when two people own them. Findings sort Red, Yellow, then Green, and by first leg in slip order. Duplicates
by code and leg set drop.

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
| Yellow | `one_game_pile` | 3+ legs in one game on a multi-game slate ("Everything in one game" when all legs sit there, else "Heavy on one game") |
| Yellow | `same_game_parlay` | 2 legs in one game on a multi-game slate (hands off to `one_game_pile` at 3+ legs) |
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

Red costs the Parlay grade; Yellow flags crowded, restricted, or pre-kickoff injury and weather heads-ups; Green marks
legs that move together (the first Green per game notes books trim same-game payouts). The linter skips `OTHER` legs,
missing games, and started games (`Game.Started`) for injuries and weather. Runners need a rushing prop or `RB`
position. `CheckComboConflict` stays unchanged for the board.

## What the slip panel shows

On open and pre-kickoff locked slips, the panel renders the slip review above the members' legs inside the header or
unified ticket card's summary strip. On live and settled slips, it renders the same compact strip below the game cards
or legs:

- **Leg row**: on open and pre-kickoff locked slips, two pills side by side (tinted hit-chance percent and Price tag).
  Each pill is a `<details>` toggle opening its receipt in place with no JS at 375 px. Live and settled leg rows
  (including game-card rows) keep only the Price tag pill; [Live progress](slips.md#live-progress) says which chance
  sits beside each price.
- **Hit-chance staircase**: on open and pre-kickoff locked slips with 1+ priced legs, `BuildChanceBreakdown` powers a
  compact horizontal **Hit chance by legs** staircase (proportional bars, a current-leg marker, vig note or combined
  percent, and takeaway line). Live and settled slips omit it.
- **Slip summary**: one compact wrapping strip of colored `<details>` tags (`slip-review-tags`) for **Parlay grade**,
  **Sweat pacing**, and Red/Yellow/Green **Construction review** flags. Each tag expands its full receipt inline below
  the row with zero JS: Parlay grade shows its verdict, score, signed rows, and `#construction-review` link; pacing
  shows its note when present; and each construction flag shows severity, title, detail, and leg chips that scroll to
  the leg row. With no graded leg, pacing, or finding, it hides.

Live slips render the Price tag pill on their game-card leg rows and the same tag strip beneath the game cards. The
panel refreshes on `slip-updated` and `board-updated`.

## What the pick tray shows

The tray computes the same review over all legs. Above the viewer's legs it renders the **Hit chance by legs**
staircase, vig note, and takeaway; each priced leg row shows its pills and receipts. Below the legs sits the same
compact `slip-review-tags` strip as the slip panel: Construction review flags filter to findings naming a viewer leg
(friend chips do not scroll here), while Parlay grade and pacing describe the whole ticket. Refreshes on `tray-updated`
and `slip-updated`.

## Surfaces

Every picking surface reads the same analyzer structs. Board rows carry a `LegReport`; the pick board, Build screen,
featured shelf, research bet page, and hub highlights strip render `leg-review-pills` from one too. Each leg shows the
tinted chance percent and the Price tag as `<details>` toggles, so both receipts open in place with no JavaScript. No
other grading chip sits on a leg.

The board sorts, groups, and falls back to the Price tag and Value score. In
[Build and Research](slips.md#build-and-research), the inline preview (`GET /build/bet/preview`) and detailed bet page
(`GET /build/bet`) share a **"Why this line is here"** thesis and neutral driver list built from cached SQLite data:
recent form vs. the line, role and usage (including same-position `Out` teammates), **Signal vs. noise**
(recency-weighted actual vs. expected opportunity and QB `CPOE` when 3+ `nflverse` weeks exist), injury status, matchup
rank, and weather. Those are facts, not scores. On the research bet page, the fair edge is `HitChance.Prob` minus the
best cached price's implied chance, shown only when a real market reference exists (the same sharp, consensus, or
two-way test `ComputeEV` uses).

The Record Book replays settled slips through `replay.Cache` and reads the Parlay letter from `ReviewSlip` for Process
vs. Outcome.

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
| **Clean Lines** | 2–3 leg tuple from the game-line pool (cross-game unless locked to one game), highest Parlay grade then lowest hold. |
| **Price Shopper** | 2–3 leg tuple from the best-value pool (cross-game unless locked), highest grade then +EV count and hold. |
| **Game-Script Stack** | Same-game 2–3 leg combo with one of the five analyzer Green stack findings and zero Red findings; adds the SGP-tax note. |
| **All-Day Sweat** | One leg per distinct kickoff window (target 3, fallback 2); skipped for single-game locks or fewer than 2 windows. |
| **Honest Longshot** | 2–3 leg tuple from the longshot band (cross-game unless locked), highest grade then combined decimal odds. |

Builders run in deterministic style order with a bounded search; a locked single-game shelf keeps Game-Script Stack
first so it survives the two-card cap. Co-Op `MaxLegs` caps added legs (a 1-slot view builds no multi-leg bases); Versus
`ExactLegs` sets exact length and checks per-leg and ticket Hit chance bounds; an active **Boost goal** raises minimum
length, filters minimum leg odds, locks SGP to one game or SGP+ across two, and checks `EvaluateBoostGoal`. A style is
dropped when it shares more than half its legs with an earlier kept base. `MaxBases` caps Quick Picks at 4 on the
Build/pick Week shelf and hub; the Game shelf loads up to 2 same-game bases and keeps at most one Game-Script Stack
card. Each `StarterBase` carries its ticket-wide Parlay grade, combined odds and Hit chance over existing plus new legs,
tagline, optional pacing line, and SGP-tax note.

`Loader.LoadStarterBases` (`internal/board/loader.go`) memoizes unconstrained shelves by week, scoped and locked games,
home book, same-game flag, `MaxLegs`, and `MaxBases`, missing when `Store.OddsVersion()` advances or the earliest scoped
kickoff arrives. Requests with slip legs, `ExactLegs`, Versus bounds, an active Boost goal, or picked rows bypass the
cache. Exact pool caps, search bounds, and cache limits live in code comments in `internal/board/starter_bases.go` and
`internal/board/loader.go`.

### Best fits, Finish my slip, and the hub strip

The pick board and Build screen render one `featured-shelf` carousel at the week level and at the top of the focused
game. The Week shelf shows 2+ slot Quick Picks on empty slips, or an inline **Finish my slip** card plus up to 6
cross-game **Best fits** cards once legs exist. **Finish my slip** uses `board.OptimizeParlays` for the active
**Safe / Balanced / Longshot** mode. The Game shelf shows up to 4 **Best fits in this game** cards plus at most one
same-game stack loaded from `board.BuildStarterBases` with `SameGameOnly` and `LockedGameID` set to the open game; the
stack always carries the SGP-tax note. Best Fit cards carry a top tag (`+EV`, `Low vig`, `Good Price`, or `Stats edge`),
a plain-English fit reason, price-chance pair, `+ Add`, and a `Why?` disclosure loading `GET /build/bet/preview`. Finish
cards show the missing legs with their chances, combined Parlay grade and price-chance pair, and one `+ Add`. Every
shelf card renders through `price-chance`.

`research.BuildBestFits` ranks cached candidates against the active slip: cross-game first, strict
**Positive expected value (+EV)** first when EV is at least 0.5% against a sharp, consensus, or two-way fair reference,
then honest low-vig and stats. It drops `Rip Off` and Red-conflicting picks.

The slip hub keeps its lazy `GET /slips/{id}/highlights` strip backed by `board.Suggestions` (`SelectHighlights`, or
`board.OptimizeParlays` with `legs=2..6`) and the `HighlightsView` cards: `starter-bases-shelf` Quick Picks on a 2+ slot
empty slip, or **Best fits for this slip** / **Cleanest builds** once legs exist. A **Safe / Balanced /
Longshot** toggle and the **Auto | 2 | 3 | 4 | 5 | 6** leg-count bar stay on that hub strip via
`?risk=&legs=`. With `legs` set, `board.OptimizeParlays` returns only new legs for one-tap batch add (cross-game by
default on multi-game slates, with a 2-leg fallback on a short slate), and an active **Boost goal** filters minimum leg
odds, SGP shape, and minimum legs, keeping only Red-conflict-free combos passing `board.EvaluateBoostGoal`.

- **Balanced** (default) keeps `Good Price` Value-then-payout ranking and 2- and 3-leg combos.
- **Safe** prefers `Good Price` legs with 55%+ Hit chance (widening to 45% and `Fair Price` as fallback, never `Rip Off`
  heavy chalk), ranks higher Hit chance first, and caps Auto combos at 2 legs (unless a Boost goal requires more).
- **Longshot** targets `Good Price` legs at 40% Hit chance or lower (widening below 50% when scarce) and keeps 2- and
  3-leg combos.

## Post-game Process vs. Outcome

Once a slip settles, its pre-kickoff grade pairs with the result on `/slips/{id}`, `/record`, and `/record/members/{id}`
to separate build quality from variance: `A`–`B` grades yield **Clean Hit** (Won) or **Tough Beat** (Lost), and `C`–`F`
grades yield **Total Bailout** (Won) or **Book Donation** (Lost). `ClassifyProcessResult` computes this 2×2 from
leak-free grades the replay cache rebuilds from the odds archive. Pushed, voided, pending, and ungraded entries stay
unclassified.

## Slump heads-up

When a group hits 3+ consecutive settled losses in the current season (`WON`/`PUSH` resets), `BuildSlumpNudge` renders a
non-blocking banner above `#slip-highlights`. It reads trailing losing slips' Parlay grades, Red conflicts, bloat, and
high-hold legs from `replay.Cache` alongside stored leg counts to separate `Tough Beat` variance from fixable issues,
and offers **Try Safe highlights** when Safe mode is suggested.

## Offline calibration eval

`internal/eval` and `cmd/eval` audit the analyzer against archived pre-kickoff slates without touching live request
paths or making external API calls. They load snapshots with `fetched_at < kickoff`, deduplicate each selection to one
median-price canonical line, and grade settled outcomes against final scores and archived ESPN boxscores
(`grader.GradeLeg`). The in-app [Market-Wide Eval](docs-hub.md#overview) screen (`/docs/market-eval`) serves the
precomputed nightly report cached in memory, and sandbox computes the same report from its seeded history.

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
- **Parlay grades (A–F)**: PCG-seeded 2–6 leg synthetic parlays (no duplicate or opposite-side legs) graded by
  `ReviewSlip`, reporting slips, hit %, average payout, ticket hold %, Units P/L, and ROI %.
- **Linter correlation**: empirical joint hit % vs. marginal `HitA * HitB` (fallback `P(A) * P(B)`) and directional lift
  for 2-leg same-game pairs triggering Red, Yellow, or Green `Lint` codes.
- **Pair correlation discovery**: same-game market-pair archetypes meeting `--min-samples` (default `30`) whose 95%
  Wilson CI excludes zero lift, grouped into candidate Red conflicts and Green stacks with linter coverage.
- **Weekly policy backtesting**: closing-odds simulations across 2–3 leg builds (2-leg Safe, 3-leg Balanced/Longshot,
  Cross-game 2-leg, Green-stack, Red-conflict, Low-hold Game Lines, High-hold Props) and 4–6 leg builds (4/5/6-leg Safe,
  5-leg Balanced/Longshot/Low-hold Game Lines/High-hold Props, and 5-leg Green-stack Hybrid), with 4-leg Chalk Bloat as
  control, reporting hit %, payout, hold %, Units P/L, and ROI % by ticket size.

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

- [Analyzer rules](../reference/analyzer-rules.md): stable codes, points, and triggers for every grade, pacing window,
  and lint finding.
- [Odds math](../reference/odds-math.md): de-vigging, combined odds, and implied probability.
- [Slips](slips.md): the legs, pick board, and research surfaces the review reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nflverse, and expected-opportunity signals come from.
