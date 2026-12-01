---
id: analyzer
title: Analyzer
type: concept
summary: How the plain-Go analyzer turns legs, markets, and kickoffs into hit chance, Value grades, a Parlay grade, sweat pacing, and a construction linter on the slip panel and pick tray.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, market, hold, odds, tone, slips, tray]
budget:
  max_lines: 290
  max_spans_per_100_lines: 70
  reason: Covers the five review outputs, the linter table, and the two surfaces that render them in one concept doc.
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on a slip. It says how often each leg hits, what each price is worth against the
market, how the whole ticket reads, when the afternoon gets long, and where legs fight each other. It never blocks a
pick: every leg stays allowed.

`internal/analyzer`'s review functions are pure Go: `GradeLeg`, `ReviewSlip`, and `Lint`. No I/O, clock, network, or
LLM. The slip panel and the pick tray call `ReviewSlip` once per request over cached SQLite signals, so every pill,
receipt, and banner on both surfaces comes from the same review.

```mermaid
flowchart LR
  Leg["Leg + Game"] --> Quote["MarketQuote: median implied, hold, book count"]
  Leg --> Key["Key-number check"]
  Quote --> HC["HitChance"]
  Quote --> VG["ValueGrade"]
  Key --> VG
  HC --> LR["LegReport"]
  VG --> LR
  Legs["All slip legs"] --> Lint["Lint rules"]
  Kick["Game.Kickoff"] --> Pace["SweatPacing"]
  LR --> Review["SlipReview"]
  Lint --> Review
  Pace --> Review
  Review --> Panel["Slip panel"]
  Review --> Tray["Pick tray"]
```

`SlipReview` carries one `LegReport` per leg, the `ParlayGrade`, the `SweatPacing`, and the `LintFinding` list. The web
view models in `internal/web/review.go` only map fields to template slots and CSS classes. Every number and sentence a
pill, receipt, or banner shows is written in the analyzer, and a test keeps literal grading copy out of the templates.

## Hit chance

`HitChance` is the chance a leg lands, plus the tint and payout lines its receipt shows.

- `Prob` is the fair reference's no-vig probability when one exists (`NoVig` is true), else the price's implied chance.
- `Percent` rounds to a whole percent. Below 1% reads `<1%`; above 99% reads `>99%`.
- `Band` picks one of four tints: `1` at 65% or more, `2` from 45% to 65%, `3` from 25% to 45%, and `4` below 25%.
  Band never appears as a word. It picks a tint and one summary line, such as "Usually hits. Pays like it." or "A real
  swing. This is where the fun is." No summary judges the pick.
- `PayoutMult` is the leg's decimal price. On a slip, `PayoutShare` is `ln(leg decimal) / ln(ticket decimal)`, and the
  receipt reads "Carries 31% of the ticket's payout." Off a slip the share is zero and the line hides.

Four neutral tokens, `--chance-1` through `--chance-4`, run from filled to outlined in every theme. They never reuse
the grade, danger, warning, or positive palettes, so a long shot gets a cooler tint rather than a bad color. A leg's
chance does not change when other legs join the slip; only its payout-share line does.

## Value grade

A leg with a price and a known market gets a Value grade: a letter from `A` to `F` with no `+` or `-`, scored as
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

Letters use one band table for every grade: `A` 85–100, `B` 73–84, `C` 60–72, `D` 48–59, and `F` below 48.
`Verdict` comes from a Go table keyed by the letter and the row with the largest absolute impact, for example
"Expensive insurance. Pays almost nothing and can still sink you." for a chalk-tax `C`. `Facts()` returns up to three
rows that moved the score, largest first, or the informational row when none did; the receipt renders those.

Win probability is not in the score. A fair `+250` prop at ordinary hold grades `A`, and a `−500` favorite grades `C` on
the chalk tax alone. The letter is standalone: it stays the same when the leg joins a slip, and the ticket's own read
lives in the Parlay grade. A leg with no game, no price, or an `OTHER` market gets no Value grade and shows no letter
pill.

### Price against the market

`MarketQuote` reads the same grouped odds as the sharp benchmarks and records the median raw implied chance across
traditional books, the median two-way hold at that line, and how many books priced the side. `BuildMarketQuotes` fills
`Game.Quotes` as `BuildSharpLineBenchmarks`' sibling, and the price rows look up the leg's exact selection and line:

- With 3 or more books, the leg's implied chance is compared with the median. Two or more points better is +4, one or
  more is +2, one or more worse is −2, two or more worse is −5.
- With fewer than 3 books, or no quote, the `price_thin` info row appears and the price does not move the score.

Hold drag uses the measured two-way overround when the market has one, else a baseline: 4.5% for spreads, totals, and
moneylines; 7% for team totals; 8% for yardage, receptions, and rush attempts; 9% for passing touchdowns and kicker
points; 12% for anytime touchdowns. A baseline row labels the number "(est.)".

## Parlay grade

`ParlayGrade` scores the ticket from the average leg score. The first row carries the mean, so `Score == Σ Rows.Impact`
holds.

| Row | Rule | Impact |
| --- | ---- | ------ |
| Leg average | Mean Value score of the graded legs | the mean |
| Bloat | 4 or more legs whose per-leg multiplier is under 1.55 | −3 per leg past 3, cap −15 |
| Vig stack | Ticket hold above 25% | −1 per 2 points over, rounded up, cap −10 |
| Construction conflicts | Each Red finding | −8 each, cap −20; links to `#construction-review` |
| No price yet | A leg without a Value grade | 0 |
| Floor | The sum lands below zero | lifts the total to 0 |

Bloat reads the legs' own prices and names the payout in standard legs: "7 legs for 3.8×. That pays like 2 standard
legs." Vig stack de-vigs each leg with its no-vig chance or baseline hold and counts the legs at 8% hold or more.
Letters use the Value bands. A slip with no graded legs gets no Parlay letter; unpriced legs are counted and left out of
the average.

## Sweat pacing

`SweatPacing` groups legs by their Eastern kickoff window: Thursday `TNF`, Friday or Saturday `Sat`, Sunday before noon
`Intl`, noon to 3:59 PM `Early`, 4:00 to 6:59 PM `Late`, 7 PM or later `SNF`, Monday `MNF`, and any other day its short
weekday name. `Line` joins the windows in kickoff order, such as "3 Early · 2 Late · 1 SNF".

`Note` picks the first match: one or two legs outside Sunday while three or more sit on Sunday ("1 leg waits for Monday
night. Long sweat."), or three or more legs all in `Early` ("All eggs in the 1 PM basket. Done by 4:30."). Otherwise it
is empty. Pacing never moves a grade.

## Construction linter

`Lint` checks how the legs fit together. Each finding carries a code, severity, title, detail, and the legs it names,
with owners when two people own them. Findings sort Red, Yellow, then Green, and by first leg in slip order. Duplicates
by code and leg set drop.

| Severity | Code | Fires when |
| -------- | ---- | ---------- |
| Red | `fav_spread_under` | A favorite spread at −6.5 or shorter plus the game total `UNDER` |
| Red | `pass_vs_rush` | A `PASS_YDS` `OVER` plus a different same-team player's `RUSH_YDS` or `RUSH_ATT` `OVER` |
| Red | `dog_spread_fav_ml` | An underdog spread plus the opponent's `ML` |
| Red | `trailing_rb` | An underdog at +4.5 or longer, or the dog's `ML`, plus a same-team rushing `OVER` |
| Red | `total_contradiction` | A total `UNDER` plus two or more same-game legs that need points |
| Red | `blowout_passing` | A spread at −7 or shorter plus a same-team passing or receiving yards `OVER` |
| Red | `book_refuses` | A combination DraftKings and FanDuel reject |
| Yellow | `one_game_pile` | Three or more legs in one game |
| Yellow | `td_cluster` | Two or more `ANYTIME_TD` `YES` legs on one team |
| Yellow | `book_may_refuse` | A combination the books often restrict |
| Green | `pass_catch_stack` | A `PASS_YDS` or `PASS_TDS` `OVER` plus a same-team `REC_YDS` or `RECEPTIONS` `OVER` |
| Green | `fav_rb_td` | A favorite spread or `ML` plus a same-team runner's `ANYTIME_TD` |
| Green | `shootout_stack` | A passing `OVER`, a same-team receiving `OVER`, and the game total `OVER` |
| Green | `clock_drain_stack` | A favorite spread or `ML`, a same-team rushing `OVER`, and the opponent's team total `UNDER` |

Red findings cost the Parlay grade. Yellow is a heads-up about a crowded or book-restricted build. Green marks legs that
move together, and every Green finding inside one game appends "Books know these move together, so same-game payouts
come in lower than the straight math."

The linter skips `OTHER` legs, legs without a game, and legs whose game is missing. A runner is a player with a rushing
prop on the slip or a roster position of `RB`. An empty position fails soft, so the runner rules stay quiet.
`CheckComboConflict` keeps its signature for the pick board's inline note.

## What the slip panel shows

The panel renders the review under the members' legs:

- **Leg row**: two pills side by side, the tinted hit-chance percent and the Value letter. Each is a `<details>` toggle
  that opens its receipt in place, so it works without JavaScript and at 375 px. No other grading chip sits on a leg.
- **Slip summary**: the Parlay grade card with its verdict, score, signed rows, and a link to `#construction-review`;
  the pacing line and note beneath it; then the **Construction review** section with Red, Yellow, and Green banners.
  Each banner shows its severity, title, detail, and leg chips that scroll to the leg row.
- With no graded leg, no pacing, and no finding, the section hides.

Live slips render the same pills on their game-card leg rows and the same review beneath the game cards. The panel
refreshes on `slip-updated` and `board-updated`.

## What the pick tray shows

The tray computes the same review over every member's legs, so a leg grades the same in the panel and the tray. It
attaches each viewer leg's report to that leg, renders the same pills and receipts, and filters the construction
banners to findings naming at least one of the viewer's legs. The Parlay grade and pacing still describe the whole
ticket. The tray refreshes on `tray-updated` and `slip-updated`.

A banner chip for a friend's leg points at a row the tray does not show. The finding still renders, and the viewer's own
chips scroll.

## Surfaces on the older engine

The pick board, highlights strip, and research bet page still read `analyzer.ActiveEngine` (`EngineV2`) through
`GradeView`: a Build Grade letter and descriptor, Price efficiency, Script Fit, Reach, context notes, and warning cards.
The Record Book shows letters replayed by that same engine. `ScoreLeg`, `ScoreSlip`, `EvaluateSlip`, and `AnalyzeSlip`
remain their entry points. [Analyzer rules](../reference/analyzer-rules.md) documents that engine's rules, caps,
overlays, and the v1 rubric.

### Build Grades and 3-layer progressive disclosure

On the board and the research bet page, a gradable option still opens the Build Grade drawer at phone width:

- **Layer 1 (glance card)**: the one letter and two-word descriptor, human-first hit chance ahead of American odds, up
  to three signal pills, and a **Heads up** line for the strongest context note.
- **Layer 2 (breakdown drawer)**: the score rows with signed points, a Market Reality box against Slip Diagnostics, the
  Reach bar, context notes, the display meters, and any cleanup nudge.
- **Layer 3 (inline "Why?" popovers)**: live-number explanations of implied probability, hold, and correlation tax.

The slip panel and pick tray no longer use this drawer. Their pills and receipts are the whole review.

## Cleanest builds (highlights)

While a slip is open and the viewer still needs picks, `board.SelectHighlights` (`internal/board/highlights.go`)
surfaces top A-grade fair-price plays from cached SQLite odds using `LoadBoardSignals`, with no external API calls. With
no legs on the slip, the strip reads **"Cleanest builds on the board"** (or **"Cleanest builds in this game"** in
`#pick-detail`) and means picks priced at or better than fair. Once the slip has legs, `HighlightOptions.SlipLegs`
switches it to **"Best fits for this slip"**, which drops legs already picked, prefilters to a B or better standalone
grade (24 candidates), scores each against the open slip, and keeps the A grades ranked by in-context score. Parlay
combos stay on the no-slip path. `TestSelectHighlightsFitLatencyBudget` holds the full-slate strip under the 100 ms
ceiling.

## Post-game Process vs. Outcome

Once a slip settles, its pre-kickoff grade pairs with the result on `/slips/{id}`, `/record`, and
`/record/members/{id}` to separate build quality from variance: `A`–`B` grades yield **Clean Hit** (Won) or **Tough
Beat** (Lost), and `C`–`F` grades yield **Total Bailout** (Won) or **Book Donation** (Lost).
`ClassifyProcessResult` computes this 2×2 from leak-free grades the replay cache rebuilds from the odds archive.
Pushed, voided, pending, and ungraded entries stay unclassified.

## Inputs

`GradeLeg` takes one leg, its game, and whether the game exists. `ReviewSlip` takes the slip's analyzer legs and a map of
games keyed by game ID. `LoadSlipSignals` loads games (with kickoffs, market quotes, weather, injuries, and sharp
lines) and player stats in batched SQLite queries and fails soft when a feed is stale. Callers build legs with
`analyzerLegsForSlip` and call `FillPositions` before grading, so the runner rules see roster positions. A leg whose
game is missing still gets a hit chance from its price and no Value grade.

## Tone

Pills, receipts, and banners read like a sharp friend's heads-up: short, specific, and funny. No row scolds the person,
and no copy uses "+EV", edge, bankroll, or win-probability language.

## Related

- [Analyzer rules](../reference/analyzer-rules.md): the older engine's warning families, scoring, overlays, and v1 rubric.
- [Odds math](../reference/odds-math.md): de-vigging, combined odds, and implied probability.
- [Slips](slips.md): the legs and tray the review reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nflverse, and expected-opportunity signals come from.
