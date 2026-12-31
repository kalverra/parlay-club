---
id: analyzer-rules
title: Analyzer rules
type: reference
summary: Stable codes, triggers, and points for hit chance, price tags, the book's cut and callouts, sweat pacing, the construction linter, and fair-reference resolution.
tags: [analyzer, grading, hit-chance, value, parlay, lint, construction, pacing, fair-reference, process, market, hold, odds, slips, correlation, severity]
---

# Analyzer rules

## Overview

`internal/analyzer` holds the review under a slip. `GradeLeg`, `ReviewSlip`, and `Lint` are pure and deterministic: no
I/O, no clock, no network, and no LLM calls. The same code runs on the slip panel, the pick tray, the board, the Build
screen and featured shelf, research, highlights, and the Record Book replay.

`ReviewSlip` returns a `SlipReview` with one `LegReport` per leg, the `BookCut`, the `Callout`, the `BuildScore`, the
`SweatPacing`, and the `LintFinding` list. A `LegReport` carries a `HitChance`, a `ValueGrade`, an `ExpectedValue`
(`EV`), and its `LegCut`. Every number and sentence a pill, receipt, or banner shows is written in the analyzer; the web
layer only maps fields to template slots.

`Catalog()` lists every guide section, Value and cut/callout row, and lint code with its label, rule, points, and
anchor. `/docs/grading` renders that slice, so the guide and the engine cannot drift apart. Anchors are `#hit-chance`,
`#value-grade`, `#ticket-cost`, `#sweat-pacing`, and `#lint-<code>`, with `#parlay-grade` kept as an alias target beside
`#ticket-cost` for old links.

There is no separate model, grading engine interface, or probability artifact. Every read comes from the market prices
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
- Weather, injuries, and nflverse EPA do not move a Price tag, the book's cut, the build score, or a callout. Severe
  outdoor weather and Out, IR, or Doubtful injury listings surface as non-blocking Yellow linter heads-ups before
  kickoff.
- Finding details never name players, owners, teams, or lines. Surfaces show each named leg and its owner from `LegIDs`.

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
stays the same when the leg joins a slip, and the ticket's own read lives in the book's cut and callout.

### Price against the market

With three or more books, the leg's implied chance is compared with `MedianImplied`. Two or more points better is `+4`,
one or more is `+2`, one or more worse is `−2`, and two or more worse is `−5`. With fewer than three books, or no quote,
`price_thin` appears and the price does not move the score.

### Hold baselines

Measured hold wins when the market quoted both sides at the leg's line; that `hold_drag` row scores. Otherwise the row
is `hold_drag_est`, labels the number "(est.)", and never moves the score or tag. `baselineHold` still supplies the
ticket-hold estimate behind `LegHold`, each leg's `LegCut`, and the hidden build score.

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

## Build score

`BuildScore` is the hidden number that ranks suggestions. It starts from the average Value score of the graded legs and
charges for a long build that pays little, a stacked hold, and every Red construction finding, then floors at zero. No
surface shows the score or a letter; `Scored` is false when no leg has a Price tag, and `Bloat` records whether the
bloat charge fired. The numeric result matches `ScoreParlay`.

| Part | Rule | Impact |
| ---- | ---- | ------ |
| Leg average | Mean Price tag score of the graded legs, rounded | the mean |
| Bloat | 4+ priced legs whose per-leg multiplier is under 1.55 | −3 per leg past 3, cap −15 |
| Vig stack | Ticket hold above 25% | −1 per 2 points over, rounded up, cap −10 |
| Construction conflicts | Each Red finding | −8 each, cap −20 |
| Floor | The sum lands below zero | lifts the total to 0 |

Bloat reads the legs' own prices, never a same-game discount: `m = ticket_dec^(1/n)`. Vig stack is
`1 − Π(fair_i × dec_i)`, using each leg's no-vig chance or its baseline-hold estimate. Same-game pricing is not modeled;
the cut receipt's same-game note tells people books cut those payouts lower. Unpriced legs are left out of the average.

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

Pacing never moves a price tag, cut, or build score.

## Construction linter

`Lint` checks how the legs fit together. Each finding carries a code, severity, kind, short label, title, one-sentence
detail, the legs it names, and whether every named leg is in one game. The short label is at most 24 characters; the
detail is at most 100 characters, names no player, owner, team, or line, and never carries a same-game sentence. `Kind`
picks the symbol (`together`, `apart`, `crowded`, `book`, or `report`) while severity picks the color.

| Severity | Code | Kind | Short | Fires when |
| -------- | ---- | ---- | ----- | ---------- |
| Red | `fav_spread_under` | apart | Blowout vs. quiet game | A favorite spread at −6.5 or shorter plus the game total `UNDER` (folds into `total_contradiction` when both match the same `UNDER`) |
| Red | `dog_spread_fav_ml` | apart | Needs a narrow win | An underdog spread at +3.5 or shorter plus the opponent's `ML` |
| Red | `trailing_rb` | apart | Trailing cuts runs | An underdog at +4.5 or longer, or a +175 or longer `ML`, plus a same-team rushing `OVER` |
| Red | `total_contradiction` | apart | Under fights the overs | A total `UNDER` plus two or more same-game legs that need points (folds in any same-game favorite spread at −6.5 or shorter) |
| Red | `total_over_contradiction` | apart | Over fights the unders | A total `OVER` plus two or more same-game passing, receiving, or team-total `UNDER`s (skipped when every leg is a team total already caught by `book_refuses`) |
| Red | `blowout_passing` | apart | Blowout cuts passing | A spread at −9.5 or shorter plus a same-team passing or receiving yards `OVER` |
| Red | `book_refuses` | book | Books won't take it | A combination DraftKings and FanDuel reject |
| Yellow | `pass_vs_rush` | apart | Share the ball | A `PASS_YDS` `OVER` plus a different same-team player's `RUSH_YDS` or `RUSH_ATT` `OVER` |
| Yellow | `dog_spread_fav_ml_middle` | apart | Room in the middle | An underdog spread above +3.5 plus the opponent's `ML` |
| Note | `one_game_pile` | crowded | 3 in one game | Three or more legs in one game on a multi-game slate (`Everything in one game` when every leg sits there, else `Heavy on one game`) |
| Note | `same_game_parlay` | crowded | 2 in one game | Exactly two legs in one game on a multi-game slate (hands off to `one_game_pile` at three or more legs) |
| Yellow | `td_cluster` | crowded | Same end zone | Two or more `ANYTIME_TD` `YES` legs on one team |
| Yellow | `receiver_cluster` | crowded | Share the targets | Two or more distinct same-team receivers' `OVER`s with no quarterback passing `OVER` on the slip |
| Yellow | `injured_player` | report | Injury status | Pre-kickoff player leg whose player is listed `Out`, `IR`, or `Doubtful` (grouped per player in each game; `Questionable` stays quiet; the live finding's Short is the player's listed status) |
| Yellow | `weather_over` | report | Weather risk | Pre-kickoff outdoor game with `18+` mph wind, `28+` mph gusts, `0.15+` in rain, or freezing precip beside `TOTAL`, `TEAM_TOTAL`, `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`, or `KICKER_PTS` `OVER`s (grouped per game) |
| Yellow | `book_may_refuse` | book | Books may block it | A combination the books often restrict |
| Green | `pass_catch_stack` | together | Rise together | A `PASS_YDS` or `PASS_TDS` `OVER` plus a same-team `REC_YDS` or `RECEPTIONS` `OVER` |
| Green | `quiet_game_stack` | together | Both want a quiet day | A passing `UNDER` plus a same-team receiving `UNDER`, folding in the game total `UNDER` when present |
| Green | `fav_rb_td` | together | A lead helps the TD | A favorite at −2.5 or shorter, or a −140 or shorter `ML`, plus a same-team runner's `ANYTIME_TD` |
| Green | `dog_passing_stack` | together | Chasing helps both | An underdog spread at +6.5 or longer plus a same-team passing or receiving yards `OVER` |
| Green | `shootout_stack` | together | All need a shootout | A passing `OVER`, a same-team receiving `OVER`, and the game total `OVER` |
| Green | `clock_drain_stack` | together | Same game script | A favorite spread or `ML`, a same-team rushing `OVER`, and the opponent's team total `UNDER` |

Red findings lower the hidden build score. Yellow is a heads-up about a crowded, book-restricted, or pre-kickoff injury
or weather build. Note is a plain count with no warning, covering two or three legs in one game on a multi-game slate.
Green marks legs that move together; the book cut receipt's same-game note carries the lower SGP payout point once.

`book_refuses` covers duplicate selections, opposite sides of the same market, same-team `ML` plus `SPREAD`, an `ML`
beside the opponent's favorite `SPREAD`, and mutually exclusive `TEAM_TOTAL`s against the game `TOTAL`.
`book_may_refuse` covers same-player inverse prop pairs on opposite sides, duplicate player-market milestones, and
`KICKER_PTS` beside a game or team total. `CheckComboConflict` keeps the same predicates and signature for the pick
board's inline note.

> Blowout vs. quiet game: A favorite blowout and the under want different games.
>
> 3 in one game: 3 legs share one game, so one game script decides them all.

Findings de-duplicate by code and leg set, then sort Red, Yellow, Green, then Note, and by first leg in slip order. The
linter skips `OTHER` legs, legs without a game, and legs whose game is missing.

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
  do not miss). Expected value never changes `ValueGrade` / `Price tag`, the book's cut, or the build score.

## Process vs. Outcome

Post-game, `ClassifyProcessOutcome(checked, flagged, won)` pairs whether a settled slip was checked before kickoff and
whether its callout fired with its result. `ClassifyProcessResult(checked, flagged, result)` maps a `parlay.Result` the
same way.

| Pre-kickoff check | Won | Lost |
| ----------------- | --- | ---- |
| Checked, nothing flagged | Clean Hit | Tough Beat |
| Checked, callout fired | Total Bailout | Book Donation |

An unchecked slip stays unclassified. Pushed, voided, and pending entries also return the zero value. Clean Hit reads
*"Nothing flagged, and it paid."*; Tough Beat *"Nothing flagged, and it missed. Most parlays do."*; Total Bailout
*"We flagged a problem, and it hit anyway."*; Book Donation *"We flagged a problem, and it missed."*

## Where the codes show up

Every surface reads the same structs. The slip panel and tray render both leg pills with their receipts. The slip panel
also shows the compact wrapping strip (`slip-review-tags`) for the Book's cut chip and receipt, Note chips, Sweat
pacing, and Construction review leg links, plus the callout when one fires. Each `leg-link` row is a `<details>`: closed
it shows up to three compact leg pictures, the kind symbol, and the short label; opened it shows the one-sentence
detail, named legs with owners, and the guide link. Rows sort Red, Yellow, Green, the callout counts toward the three
visible rows, and the rest sit behind `+N more`; each named leg row wears its loudest finding's kind symbol, and a
finding appears once per surface. The tray keeps only findings that name one of the viewer's legs. The board, the Build
screen and featured shelf, research, and highlights render the same leg pills; highlights prefer `Good Price` legs,
widen to `Fair Price` to fill, never emit `Rip Off`, and drop candidates that add a Red finding. The Record Book replays
settled slips through `internal/replay` and reads the replay summary's check, callout, and cut for Process vs. Outcome
and history.

## Related

- [Analyzer](../concepts/analyzer.md): the surfaces and the review behavior.
- [Odds math](odds-math.md): implied probability, de-vigging, and payouts.
- [Docs hub](../concepts/docs-hub.md): the grading guide and help bubbles.
- [Record book](../concepts/record-book.md): replay, cut, and Process vs. Outcome.
