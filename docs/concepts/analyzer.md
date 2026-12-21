---
id: analyzer
title: Analyzer
type: concept
summary: How the plain-Go analyzer turns legs, markets, and kickoffs into hit chance, price tags, a Parlay grade, sweat pacing, and a construction linter across the slip panel, tray, board, research, and highlights.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, board, research, highlights, market, hold, odds, tone, slips, tray]
budget:
  max_lines: 305
  max_spans_per_100_lines: 70
  reason: Covers the five review outputs, the linter table, and every surface that renders them in one concept doc.
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on a slip. It says how often each leg hits, what each price is worth against the
market, how the whole ticket reads, when the afternoon gets long, and where legs fight each other. It never blocks a
pick: every leg stays allowed.

`internal/analyzer`'s review functions are pure Go: `GradeLeg`, `ReviewSlip`, and `Lint`. No I/O, clock, network, or
LLM. The slip panel and the pick tray call `ReviewSlip` once per request over cached SQLite signals, so every pill,
receipt, and banner on both surfaces comes from the same review. The pick board, explorer, research bet page, and
highlights strip call `GradeLeg` and `Lint` over the same cached rows.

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

`SlipReview` carries one `LegReport` per leg, the `ParlayGrade`, the `SweatPacing`, and the `LintFinding` list. The web
view models in `internal/web/review.go` only map fields to template slots and CSS classes. Every number and sentence a
pill, receipt, or banner shows is written in the analyzer, and a test keeps literal grading copy out of the templates.

## Hit chance

`HitChance` is the chance a leg lands, plus the tint and payout lines its receipt shows.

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

On open and graded slips, the panel renders the review under the members' legs; on pre-kickoff locked slips (not in Live
mode), the review renders above the members' legs in the unified ticket card's summary strip:

- **Leg row**: on open and pre-kickoff locked slips, two pills side by side, the tinted hit-chance percent and the Price
  tag, plus a display-order numbered badge (`1, 2, 3...`) and per-leg **Hit** / **Payout** mini-bars when 2+ priced legs
  exist. Each pill is a `<details>` toggle that opens its receipt in place, so it works without JavaScript and at 375
  px. Live and settled leg rows (including game-card leg rows) omit the hit-chance pill, numbered badge, and mini-bars,
  keeping only the Price tag pill so only Before and Now probabilities appear. No other grading chip sits on a leg.
- **Pre-game quadrant**: on open and pre-kickoff locked slips with 1+ priced legs, `BuildChanceBreakdown` powers the
  inline-SVG **Hit chance × Price tag** quadrant (payout-scaled numbered dots, Red lint ring, deterministic collision
  nudging), a compact geometric-mean leg-count compounding strip (percentage-only), vig note, and a friendly takeaway
  line (for 2+ legs). Live and settled slips omit the quadrant.
- **Slip summary**: on open and graded slips, the Parlay grade card with its verdict, score, signed rows, and a link to
  `#construction-review`; the pacing line and note beneath it; then the **Construction review** section with Red,
  Yellow, and Green banners. On pre-kickoff locked slips, the summary strip pairs a compact Parlay grade pill (with
  expandable receipt) and Sweat pacing pill beside combined odds, with any Construction review banners directly
  underneath. Each banner shows its severity, title, detail, and leg chips that scroll to the leg row.
- With no graded leg, no pacing, and no finding, the section hides.

Live slips render the Price tag pill on their game-card leg rows and the same review beneath the game cards. The panel
refreshes on `slip-updated` and `board-updated`.

## What the pick tray shows

The tray computes the same review over every member's legs, so a leg grades the same in the panel and the tray. Above
the viewer's legs it renders the same **Hit chance × Price tag** quadrant card, compounding strip, and takeaway line,
and on each priced leg row it shows the matching numbered badge, the same pills and receipts, and **Hit** / **Payout**
mini-bars (for 2+ priced legs). It filters the construction banners to findings naming at least one of the viewer's
legs. The Parlay grade and pacing still describe the whole ticket. The tray refreshes on `tray-updated` and
`slip-updated`.

A banner chip for a friend's leg points at a row the tray does not show. The finding still renders, and the viewer's own
chips scroll.

## Surfaces

Every picking surface reads the same analyzer structs. Board rows carry a `LegReport`; the explorer, research bet page,
and highlights strip render `leg-review-pills` from one too. Each leg shows the tinted chance percent and the Price tag
as `<details>` toggles, so both receipts open in place with no JavaScript. No other grading chip sits on a leg.

The board sorts, groups, and falls back to the Price tag and Value score. In [Research](slips.md#research), the inline
preview (`GET /research/bet/preview`) and detailed bet page (`GET /research/bet`) share a **"Why this line is here"**
thesis and neutral driver list built from cached SQLite data: recent form vs. the line, role and usage (including
same-position `Out` teammates), injury status, matchup rank, and weather. Those are facts, not scores.

The Record Book replays settled slips through `replay.Cache` and reads the Parlay letter from `ReviewSlip` for Process
vs. Outcome.

## Cleanest builds (highlights)

While a slip is open and the viewer still needs picks, `board.SelectHighlights` (`internal/board/highlights.go`)
surfaces clean `Good Price` plays from cached SQLite odds using `LoadBoardSignals`, with no external API calls. With no
legs on the slip, the strip reads **"Cleanest builds on the board"** (or **"Cleanest builds in this game"** in
`#pick-detail`) and keeps up to 3 `Good Price` legs, ranked by Value score then payout. Two- and three-leg combos are
built from those `Good Price` legs and keep only sets with no Red construction finding, ranked by Parlay grade.

Once the slip has legs, `HighlightOptions.SlipLegs` switches it to **"Best fits for this slip"**. The strip drops legs
already picked, prefilters to a 24-candidate pool ranked by Value score, then checks each candidate with `Lint` against
the open slip: a candidate that adds a Red finding drops, one that adds a Green finding moves to the front with that
finding's title as its reason, and the rest re-rank by Value score. A same-game add therefore leads only when the linter
says the legs move together, and a Red conflict disappears. Parlay combos stay on the no-slip path because they are not
scored against the open slip. `TestSelectHighlightsFitLatencyBudget` holds the full-slate strip under the 100 ms
ceiling.

A **Safe / Balanced / Longshot** toggle and slip-hub **Auto | 2 | 3 | 4 | 5 | 6** leg-count bar in
`highlights-strip` swap the strip in place via `GET /slips/{id}/highlights?risk=&legs=` (with optional `&game=` on
`#pick-detail`) without changing `Price tag` grading. When the risk query parameter is omitted, slip and game highlights
default to the slip's group risk-vote posture (defaulting to **Balanced** when unvoted); explicit risk parameters still
act as local preview overrides. When `legs` (`2`–`6`) is set on the slip hub, `board.OptimizeParlays`
(`internal/board/optimizer.go`) runs a bounded branch-and-bound search over cached rows, completing existing open-slip
legs without Red findings and returning only the newly suggested legs for one-tap batch add:

- **Balanced** (default) keeps the `Good Price` Value-then-payout ranking and 2- and 3-leg combos (or weights
  `ParlayGrade`, joint hit probability, ticket hold, and Green stacks when `legs` is set).
- **Safe** prefers `Good Price` legs with at least a 55% Hit chance (widening to 45% and `Fair Price` only as a
  fallback, never `Rip Off` heavy chalk), ranks higher Hit chance first, and caps Auto combos at 2 legs.
- **Longshot** targets `Good Price` legs at 40% Hit chance or lower (widening below 50% when scarce) and keeps 2- and
  3-leg combos (or weights higher combined odds and Green stacks when `legs` is set).

## Post-game Process vs. Outcome

Once a slip settles, its pre-kickoff grade pairs with the result on `/slips/{id}`, `/record`, and `/record/members/{id}`
to separate build quality from variance: `A`–`B` grades yield **Clean Hit** (Won) or **Tough Beat** (Lost), and `C`–`F`
grades yield **Total Bailout** (Won) or **Book Donation** (Lost). `ClassifyProcessResult` computes this 2×2 from
leak-free grades the replay cache rebuilds from the odds archive. Pushed, voided, pending, and ungraded entries stay
unclassified.

## Slump heads-up

When a group has three or more consecutive settled losses in the current season (`WON` or `PUSH` resets the streak),
`BuildSlumpNudge` renders a non-blocking banner inside the open slip panel above `#slip-highlights`. It reads the
trailing losing slips' Parlay grades, Red conflicts, bloat, and high-hold leg counts from `replay.Cache` alongside
stored leg counts (failing soft to leg counts when replay grades are absent) to distinguish `Tough Beat` variance from
fixable Red conflicts, heavy leg counts, or vig drag, and offers a one-tap **Try Safe highlights** button when Safe mode
is suggested and the highlights strip is available.

## Offline calibration eval

`internal/eval` and `cmd/eval` audit the analyzer against archived pre-kickoff slates without touching live request
paths or making external API calls. They load snapshots with `fetched_at < kickoff`, deduplicate each selection to one
median-price canonical line, and grade settled outcomes against final scores and archived ESPN boxscores
(`grader.GradeLeg`). The in-app [Market-Wide Eval](docs-hub.md#overview) screen (`/docs/market-eval`) serves the cached
eval report snapshot refreshed in background `Kick()`.

Run the CLI against a read-only SQLite copy (`db.OpenReadOnly`) with
`go run ./cmd/eval --db <path> [--season N] [--from-week N] [--to-week N] [--min-samples N] [--format text|json]`:

- **Data coverage**: total and final games, pre-kickoff odds and boxscore counts, raw odds rows, canonical legs, and
  settled legs by market so partial archive coverage is never silent.
- **Hit-chance calibration**: expected vs. actual hit %, calibration error (`actual - expected`), and Brier score
  overall, across the four Hit-chance bands, across 10% deciles, and by market family (`Game Lines`,
  `Yardage & Receptions`, `Anytime TD`).
- **Price tag payout efficiency**: decided legs, hit %, average two-way hold %, average odds, flat-stake Units P/L, and
  ROI % for `Good Price`, `Fair Price`, and `Rip Off`.
- **Parlay grades (A–F)**: deterministic per-week PCG-seeded 2–6 leg synthetic parlays (excluding duplicate or
  opposite-side legs) graded by `ReviewSlip`, reporting slips, hit %, average payout, average ticket hold %, Units P/L,
  and ROI %.
- **Linter correlation**: empirical joint hit % vs. marginal `HitA * HitB` (fallback `P(A) * P(B)`) and directional lift
  for 2-leg same-game pairs triggering Red, Yellow, or Green `Lint` codes (skipping single-leg findings).
- **Pair correlation discovery**: structural same-game market-pair archetypes meeting `--min-samples` (default `30`)
  whose 95% Wilson CI excludes zero lift, grouped into candidate Red conflicts and Green stacks with linter coverage.
- **Weekly policy backtesting**: deterministic closing-odds parlay simulations across the core 2–3 leg builds (2-leg
  Safe, 3-leg Balanced, 3-leg Longshot, Cross-game 2-leg, Green-stack, Red-conflict, Low-hold Game Lines, High-hold
  Props) and the 4–6 leg group constructions (4/5/6-leg Safe, 5-leg Balanced, 5-leg Longshot, 5-leg Low-hold Game Lines,
  5-leg High-hold Props, and the 5-leg Green-stack Hybrid that pairs one Green same-game stack with three disjoint-game
  legs), with 4-leg Chalk Bloat kept as a control. Reports hit %, average payout, average ticket hold %, Units P/L, and
  ROI %, grouped by ticket size in both the CLI report and the Market-Wide Eval screen.

## Inputs

`GradeLeg` takes one leg, its game, and whether the game exists. `ReviewSlip` takes the slip's analyzer legs and a map
of games keyed by game ID. `LoadSlipSignals` loads games (with kickoffs, market quotes, weather, injuries, and sharp
lines) and player stats in batched SQLite queries and fails soft when a feed is stale. Callers build legs with
`analyzerLegsForSlip` and call `FillPositions` before grading, so the runner rules see roster positions. A leg whose
game is missing still gets a hit chance from its price and no Price tag.

## Tone

Pills, receipts, and banners read like a sharp friend's heads-up: short, specific, and funny. No row scolds the person,
and no copy uses "+EV", edge, bankroll, or win-probability language.

## Related

- [Analyzer rules](../reference/analyzer-rules.md): stable codes, points, and triggers for every grade, pacing window,
  and lint finding.
- [Odds math](../reference/odds-math.md): de-vigging, combined odds, and implied probability.
- [Slips](slips.md): the legs, pick board, and research surfaces the review reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nflverse, and expected-opportunity signals come from.
