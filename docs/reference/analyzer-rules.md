---
id: analyzer-rules
title: Analyzer rules
type: reference
summary: Stable codes, triggers, and points for hit chance, price tags, the Parlay grade, sweat pacing, the construction linter, and fair-reference resolution.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, fair-reference, process, market, hold, odds, slips, correlation, severity]
---

# Analyzer rules

## Overview

`internal/analyzer` holds the review under a slip. `GradeLeg`, `ReviewSlip`, and `Lint` are pure and deterministic: no
I/O, no clock, no network, and no LLM calls. The same code runs on the slip panel, the pick tray, the board, the Build
screen and featured shelf, research, highlights, and the Record Book replay.

`ReviewSlip` returns a `SlipReview` with one `LegReport` per leg, the `ParlayGrade`, the `SweatPacing`, and the
`LintFinding` list. A `LegReport` carries a `HitChance`, a `ValueGrade`, and an `ExpectedValue` (`EV`). Every number and
sentence a pill, receipt, or banner shows is written in the analyzer; the web layer only maps fields to template slots.

`Catalog()` lists every guide section, Value and Parlay explanation code, and lint code with its label, rule, points,
and anchor. `/docs/grading` renders that slice, so the guide and the engine cannot drift apart. Anchors are
`#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, and `#lint-<code>`.

There is no separate model, grading engine interface, or probability artifact. Every grade comes from the market prices
in `db.CurrentOdds` and the plain Go rules below.

## How the review sees a slip

- A leg with an `OTHER` market, an empty `GameID`, or a `GameID` missing from the game map is skipped by the linter and
  gets no Price tag (`ValueGrade.Tag` is empty). It still gets a hit chance from its price when it has one.
- **Same team** means an equal `Team`. **Opponent** is the other team in the leg's game.
- **Favorite**: a `SPREAD` with a line below 0, or an `ML` with negative odds. **Underdog**: a `SPREAD` with a line
  above 0, or an `ML` with positive odds.
- **Passing/receiving over**: an `OVER` on `PASS_YDS`, `PASS_TDS`, `REC_YDS`, or `RECEPTIONS`.
- **Rushing over**: an `OVER` on `RUSH_YDS`, `RUSH_REC_YDS`, or `RUSH_ATT`.
- **Runner**: a player with a rushing prop on the slip, or `Leg.Position` of `RB`. The slip and board loaders fill
  `Position` from `roster_players`; an empty position fails soft and the runner rules stay quiet.
- **Sharp benchmarks**: `Game.Sharp` maps a `SharpKey` (`MarketType`, `Team`, normalized `PlayerName`, `Side`) to a
  de-vigged `SharpQuote` (preferring primary `!IsAlt` lines when a book quotes multiple lines), and `Game.SharpByLine`
  maps a `SharpLineKey` (`SharpKey` plus line key) across every quoted line. Books are tiered: **Tier 1** (`Pinnacle`,
  `Circa`, `Bookmaker`), **Tier 2** (`LowVig`, `BetOnline`), **Tier 3** (consensus across three or more traditional
  books at the exact line), and **Tier 4** (same-book two-way Power de-vig). DFS apps and exchanges stay out of
  consensus.
- **Market quotes**: `Game.Quotes` maps the same `SharpLineKey` to a `MarketQuote` from `BuildMarketQuotes`, with the
  median raw implied chance across traditional books, the median two-way hold at that line, and the book count.
- **Pre-kickoff gating**: `Game.Started` is true once `db.Game.Status` leaves `SCHEDULED` (`LIVE` or `FINAL`).
  Live-roster injury merges and the `injured_player` and `weather_over` Yellow rules skip started games.
- **Kickoffs**: `Game.Kickoff` sets the pacing window. A zero kickoff is skipped.
- Weather, injuries, and nflverse EPA do not move a Price tag or Parlay grade. Severe outdoor weather and Out, IR, or
  Doubtful injury listings surface as non-blocking Yellow linter heads-ups before kickoff.
- When a finding's legs belong to more than one person, the copy names each owner.

## Hit chance

`HitChance` is the chance a leg lands, plus the tint and payout lines its receipt shows.

| Field | Rule |
| ----- | ---- |
| `Prob` | The fair reference's no-vig probability when one exists (`NoVig` is true), else `parlay.ImpliedProb(leg.Odds)` |
| `Percent` | Whole percent. Below 0.5% reads `<1%`; above 99% reads `>99%` |
| `Band` | `1` at 65% or more, `2` from 45% to 65%, `3` from 25% to 45%, `4` below 25% |
| `PayoutMult` | The leg's decimal price |
| `PayoutShare` | `ln(leg decimal) / ln(ticket decimal)` on a slip; 0 off a slip |

Both `Summary` and `Band` describe the shape of the bet and never judge the pick:

| Band | Summary |
| ---- | ------- |
| `1` | "Usually hits. Pays like it." |
| `2` | "About a coin flip. The payout carries the upside." |
| `3` | "A real swing. This is where the fun is." |
| `4` | "Long shot. Small stake, big dream." |

`SourceLabel()` reads "Fair no-vig chance" or "Implied from the price". `PayoutShareLine()` reads "Carries 31% of the
ticket's payout." The shares of priced legs sum to one. A leg's chance does not change when other legs join the slip;
only its payout-share line does.

## Price tag

A leg with a price, a known market, and a known game gets a Price tag (`Good Price`, `Fair Price`, or `Rip Off`) on
`ValueGrade.Tag`. The score is `90 + Σ Impact` over measured rows only. The estimated hold row scores 0, so it leaves
the score alone. The worst case of every scoring row together lands at 16, so no clamp is needed, and a test holds
`Score == 90 + Σ Rows.Impact`.

| Code | Row | Fires when | Impact |
| ---- | --- | ---------- | ------ |
| `chalk_tax` | Heavy chalk tax | American price heavier than −250 | −251…−300: −8, −301…−400: −15, −401…−600: −25, past −600: −40 |
| `hold_drag` | Hold drag | Measured two-way hold above 5% | −2 per point over, cap −25 |
| `hold_drag_est` | Hold drag | Estimated market baseline above 5% (no measured two-way hold) | 0 (info row) |
| `key_good_side` | Key number | Spread at −2.5, −6.5, +3.5, or +7.5 | +3 |
| `key_bad_hook` | Bad hook | Spread at −3.5, −7.5, +2.5, or +6.5 | −4 |
| `price_best` / `price_good` | Price vs. market | Leg implied 2+ / 1+ points below the median, with 3+ books | +4 / +2 |
| `price_short` / `price_poor` | Price vs. market | Leg implied 1+ / 2+ points above the median, with 3+ books | −2 / −5 |
| `price_thin` | Price vs. market | Fewer than 3 books priced the leg, or no quote | 0 (info row) |

The tag is an evidence decision over the rows, not a cutpoint on the score:

- `Rip Off` needs a material measured negative: `chalk_tax`, `price_poor`, a measured `hold_drag` of 3 or more points
  over the 5% line (about 8% hold), or two or more negative rows (`key_bad_hook`, `price_short`, or `hold_drag`).
  `Rip Off` is checked first.
- `Good Price` needs a positive measured row (`price_best`, `price_good`, or `key_good_side`) and a measured score of 88
  or higher.
- Everything else is `Fair Price`. The estimated `hold_drag_est` row never moves the score or the tag.

`Verdict` comes from a Go table keyed by the tag and the moving row with the largest absolute impact. A chalk-driven
`Rip Off` reads "Expensive insurance. Pays almost nothing and can still sink you." A `key_good_side` `Good Price` reads
"Right side of the key. Love the number." A `Fair Price` leg with nothing measured reads "No market read yet. Nothing
was measured against this price."; a measured one reads "Fair price. Nothing measured wrong." `hold_drag_est` never
decides the verdict. `Facts()` returns up to three rows: moving rows by absolute impact first, then informational rows
in their original order, so a receipt can show both `hold_drag_est` and `price_thin`.

Win probability is not in the score. A fair `+250` prop priced better than the median earns `Good Price`, a `−500`
favorite gets `Rip Off` on the chalk tax alone, and an estimated high hold is only a note. The tag is standalone: it
stays the same when the leg joins a slip, and the ticket's own read lives in the Parlay grade.

### Price against the market

With three or more books, the leg's implied chance is compared with `MedianImplied`. Two or more points better is `+4`,
one or more is `+2`, one or more worse is `−2`, and two or more worse is `−5`. With fewer than three books, or no quote,
`price_thin` appears and the price does not move the score.

### Hold baselines

Measured hold wins when the market quoted both sides at the leg's line; that `hold_drag` row scores. Otherwise the row
is `hold_drag_est`, labels the number "(est.)", and never moves the score or tag. `baselineHold` still supplies the
ticket-hold estimate behind `LegHold` and the Parlay grade's vig stack.

| Markets | Baseline hold |
| ------- | ------------- |
| `SPREAD`, `TOTAL`, `ML` | 4.5% |
| `TEAM_TOTAL` | 7% |
| `PASS_YDS`, `PASS_COMP`, `PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `RUSH_ATT`, `LONGEST_RUSH`, `REC_YDS`, `RECEPTIONS`, `TARGETS`, `LONGEST_REC` | 8% |
| `PASS_TDS`, `PASS_INT`, `RUSH_TDS`, `REC_TDS`, `KICKER_PTS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS` | 9% |
| `ANYTIME_TD` | 12% |

> This market holds 8.2%, above the 5% line. — a `hold_drag` row.
>
> Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag. — a
> `hold_drag_est` row.
>
> Pays 1.22×. That is a lot of price for a small return. — a `chalk_tax` row.

## Parlay grade

`ParlayGrade` scores the ticket from the average leg score. The first row carries the mean, so `Score == Σ Rows.Impact`
holds.

| Code | Row | Rule | Impact |
| ---- | --- | ---- | ------ |
| `leg_average` | Leg average | Mean Value score of the graded legs, rounded | the mean |
| `bloat` | Bloat | 4+ priced legs whose per-leg multiplier is under 1.55 | −3 per leg past 3, cap −15 |
| `vig_stack` | Vig stack | Ticket hold above 25% | −1 per 2 points over, rounded up, cap −10 |
| `conflicts` | Construction conflicts | Each Red finding | −8 each, cap −20; anchors to `construction-review` |
| `no_price` | No price yet | A leg without a Price tag | 0 |
| `floor` | Floor | The sum lands below zero | lifts the total to 0 |

Bloat reads the legs' own prices, never a same-game discount: `m = ticket_dec^(1/n)`. Its detail names the payout in
standard legs: "7 legs for 3.8×. That pays like 2 standard legs."

Vig stack is `1 − Π(fair_i × dec_i)`, using each leg's no-vig chance or its baseline-hold estimate, and the detail
counts the legs at 8% hold or more. Same-game pricing is not modeled; the linter's same-game note tells people books cut
those payouts.

`Ungraded` counts legs without a Price tag; the receipt says "1 leg has no price yet" and the rest still grade. A slip
with no graded legs gets no Parlay letter and no rows. Letters use the slip bands (`A` 85–100, `B` 73–84, `C` 60–72, `D`
48–59, and `F` below 48), and `Verdict` keys off the letter and the largest non-average, non-floor row.

## Sweat pacing

`SweatPacing` groups legs by the Eastern kickoff window they land in. Legs without a game or a kickoff are skipped.

| Window | Label |
| ------ | ----- |
| Thursday | `TNF` |
| Friday or Saturday | `Sat` |
| Sunday before noon | `Intl` |
| Sunday noon to 3:59 PM | `Early` |
| Sunday 4:00 to 6:59 PM | `Late` |
| Sunday 7:00 PM or later | `SNF` |
| Monday | `MNF` |
| Any other day | Short weekday name |

`Line` joins the non-empty windows in kickoff order, such as "3 Early · 2 Late · 1 SNF". `Note` picks the first match:

1. One or two legs sit outside Sunday while three or more are on Sunday: "1 leg waits for Monday night. Long sweat."
2. Three or more legs all sit in `Early` and at least one eligible game with a kickoff sits outside `Early`: "All eggs
   in the 1 PM basket. Done by 4:30."
3. Otherwise empty.

Pacing never moves a grade.

## Construction linter

`Lint` checks how the legs fit together. Each finding carries a code, severity, title, detail, the legs it names, and
whether every named leg is in one game.

| Severity | Code | Fires when |
| -------- | ---- | ---------- |
| Red | `fav_spread_under` | A favorite spread at −6.5 or shorter plus the game total `UNDER` (folds into `total_contradiction` when both match the same `UNDER`) |
| Red | `dog_spread_fav_ml` | An underdog spread at +3.5 or shorter plus the opponent's `ML` |
| Red | `trailing_rb` | An underdog at +4.5 or longer, or a +175 or longer `ML`, plus a same-team rushing `OVER` |
| Red | `total_contradiction` | A total `UNDER` plus two or more same-game legs that need points (folds in any same-game favorite spread at −6.5 or shorter) |
| Red | `total_over_contradiction` | A total `OVER` plus two or more same-game passing, receiving, or team-total `UNDER`s (skipped when every leg is a team total already caught by `book_refuses`) |
| Red | `blowout_passing` | A spread at −9.5 or shorter plus a same-team passing or receiving yards `OVER` |
| Red | `book_refuses` | A combination DraftKings and FanDuel reject |
| Yellow | `pass_vs_rush` | A `PASS_YDS` `OVER` plus a different same-team player's `RUSH_YDS` or `RUSH_ATT` `OVER` |
| Yellow | `dog_spread_fav_ml_middle` | An underdog spread above +3.5 plus the opponent's `ML` |
| Yellow | `one_game_pile` | Three or more legs in one game on a multi-game slate (`Everything in one game` when every leg sits there, else `Heavy on one game`) |
| Yellow | `same_game_parlay` | Exactly two legs in one game on a multi-game slate (hands off to `one_game_pile` at three or more legs) |
| Yellow | `td_cluster` | Two or more `ANYTIME_TD` `YES` legs on one team |
| Yellow | `receiver_cluster` | Two or more distinct same-team receivers' `OVER`s with no quarterback passing `OVER` on the slip |
| Yellow | `injured_player` | Pre-kickoff player leg whose player is listed `Out`, `IR`, or `Doubtful` (grouped per player in each game; `Questionable` stays quiet) |
| Yellow | `weather_over` | Pre-kickoff outdoor game with `18+` mph wind, `28+` mph gusts, `0.15+` in rain, or freezing precip beside `TOTAL`, `TEAM_TOTAL`, `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`, or `KICKER_PTS` `OVER`s (grouped per game) |
| Yellow | `book_may_refuse` | A combination the books often restrict |
| Green | `pass_catch_stack` | A `PASS_YDS` or `PASS_TDS` `OVER` plus a same-team `REC_YDS` or `RECEPTIONS` `OVER` |
| Green | `quiet_game_stack` | A passing `UNDER` plus a same-team receiving `UNDER`, folding in the game total `UNDER` when present |
| Green | `fav_rb_td` | A favorite at −2.5 or shorter, or a −140 or shorter `ML`, plus a same-team runner's `ANYTIME_TD` |
| Green | `dog_passing_stack` | An underdog spread at +6.5 or longer plus a same-team passing or receiving yards `OVER` |
| Green | `shootout_stack` | A passing `OVER`, a same-team receiving `OVER`, and the game total `OVER` |
| Green | `clock_drain_stack` | A favorite spread or `ML`, a same-team rushing `OVER`, and the opponent's team total `UNDER` |

Red findings cost the Parlay grade. Yellow is a heads-up about a crowded, book-restricted, or pre-kickoff injury or
weather build. Green marks legs that move together, and the first Green finding in each game appends "Books know these
move together, so same-game payouts come in lower than the straight math."

`book_refuses` covers duplicate selections, opposite sides of the same market, same-team `ML` plus `SPREAD`, an `ML`
beside the opponent's favorite `SPREAD`, and mutually exclusive `TEAM_TOTAL`s against the game `TOTAL`.
`book_may_refuse` covers same-player inverse prop pairs on opposite sides, duplicate player-market milestones, and
`KICKER_PTS` beside a game or team total. `CheckComboConflict` keeps the same predicates and signature for the pick
board's inline note.

> Favorite and the under: BUF −7.5 wants a favorite runaway, but Under 37.5 wants a quiet game. They cannot both be
> right.
>
> Everything in one game: 3 legs in one game: BUF −3, Josh Allen Over 245.5 Pass Yds, and De'Von Achane Over 55.5 Rush
> Yds. One bad quarter takes them all.

Findings de-duplicate by code and leg set, then sort Red, Yellow, then Green, and by first leg in slip order. The linter
skips `OTHER` legs, legs without a game, and legs whose game is missing.

## Fair reference

`ResolveFairRef` returns the de-vigged market probability for a leg's exact selection and line. Every hit chance uses it
when it exists.

| Order | `FairSource` | Source | Notes |
| ----- | ------------ | ------ | ----- |
| 1 | `sharp` | Tier 1 or Tier 2 book | Exact line first (`Game.SharpByLine`), then `Game.Sharp` when the line matches exactly |
| 2 | `consensus` | Tier 3, three or more traditional books at the exact line | Exact line match required |
| 3 | `two_way` | Tier 4, same-book Power de-vig at the exact line | Median across books |
| 4 | `one_way_est` | Primary `ANYTIME_TD` only | `ImpliedProb(odds) / (1 + 0.12)`, clamped to 1%–99% (`Line == nil`; 2+ and 3+ TDs fall through to `none`) |
| 5 | none | No reference | The hit chance falls back to the price's implied chance (including one-sided alts and 2+/3+ TDs); the Price tag still uses the market quote when one exists |

A two-way quote pairs when its overround falls in `[0.95, 1.25]` and carries multiplicative `FairProb`, Power-devigged
`PowerFairProb`, `VigPct`, and `BookCount`. One-sided markets and unpaired quotes fail soft. `ResolveFairRef` picks
`PowerFairProb` when it exists and `FairProb` otherwise.

No source caps a Price tag. A `one_way_est` leg grades on its price like any other, and a leg with no reference still
shows a hit chance.

### Expected value

`GradeLeg` populates `LegReport.EV` via `ComputeEV(leg, fair)` using the `FairRef` resolved above:

- `Valid` is `true` only when `leg.Odds != 0`, `0 < fair.Prob < 1`, `decimal > 1`, and `fair.Source` is a market-derived
  reference (`sharp`, `consensus`, or `two_way`). Estimated one-way holds (`one_way_est`) and missing references
  (`none`) never produce `Valid` or `Positive` EV.
- `EVPct` is `(fair.Prob * DecimalOdds - 1) * 100`, and `FairOdds` converts `1 / fair.Prob` to American odds alongside
  `FairLabel` and `Source`.
- `Positive` is `true` strictly when `Valid` and `EVPct >= 0.5` (with a `1e-9` floating-point slack so exact boundaries
  do not miss). Expected value never changes `ValueGrade` / `Price tag` or `ParlayGrade` scores.

## Process vs. Outcome

Post-game, `ClassifyProcessOutcome(letter, won)` pairs a settled slip's pre-kickoff Parlay grade with its result.
`ClassifyProcessResult(letter, result)` maps a `parlay.Result` the same way.

| Parlay grade | Won | Lost |
| ------------ | --- | ---- |
| `A`–`B` | Clean Hit | Tough Beat |
| `C`–`F` | Total Bailout | Book Donation |

Pushed, voided, pending, and ungraded entries return the zero value.

## Where the codes show up

Every surface reads the same structs. The slip panel and tray render both leg pills with their receipts. The slip panel
also shows the compact wrapping strip of clickable tags (`slip-review-tags`) for the Parlay grade (with its signed
rows), Sweat pacing, and Construction review flags, each expanding its receipt inline; the tray keeps that strip without
construction findings already shown as heads-up lines, and renders those findings as sentences under the slip and its
legs. The board, the Build screen and featured shelf, research, and highlights render the same leg pills; highlights
prefer `Good Price` legs, widen to `Fair Price` to fill, never emit `Rip Off`, and drop candidates that add a Red
finding. The Record Book replays settled slips through `internal/replay` and reads the Parlay letter for Process vs.
Outcome.

## Related

- [Analyzer](../concepts/analyzer.md): the surfaces and the review behavior.
- [Odds math](odds-math.md): implied probability, de-vigging, and payouts.
- [Docs hub](../concepts/docs-hub.md): the grading guide and help bubbles.
- [Record book](../concepts/record-book.md): replay, letters, and Process vs. Outcome.
