# Design: Show the chance beside every price

## Key decisions

**Approach:** Keep one seam for turning a price into a chance: `analyzer.ResolveFairRef`, read through
`analyzer.HitChance`. Widen it so callers with only stored legs and odds can get the whole `HitChance`, remove the code
that works around it, and draw every price through one template partial. Guard tests fail when a package does its own
math or a template prints a bare price. Ruled out: a new pricing package, because the seam already exists; a chance
helper in `internal/web`, because it would be one more copy; and an odds format setting, which most people would never
open.

**Touches:** `internal/analyzer` (widen the resolver, share the combined chance), `internal/research`, `internal/board`,
`internal/slips`, `internal/record`, `internal/web`, `web/templates`, and the analyzer, slips, and Record Book docs.
Must not change: `ResolveFairRef`'s tiers and math, grades, price tags, the live **Before** and **Now** pair, Versus
rules and hiding, the pick board's live price keys, and the number of odds API calls, which stays at zero.

**Done when:** On a phone, every price a person can see has a percentage beside it without a tap, live legs show no
second pre-game number, a leg shows one chance on every screen, and the tests fail if anyone adds a second way to
compute one.

## Context

- `formatOdds` turns a price into text in about 45 places. Each view model then stores odds as a plain string, so
  templates have no chance to show unless someone remembered to add one.
- **The seam exists.** `ResolveFairRef` picks sharp, consensus, same-book two-way, or a one-way touchdown estimate.
  `hitChanceFromRef` wraps it as `HitChance` and falls back to the raw price with `NoVig` false. These already use it:
  - `ReviewSlip` and `GradeLeg`, so slips, the board, and Build.
  - `FairProbResolver`, for live progress and Versus rules, which have only stored legs and odds.
  - Replay, which saves it as `LegReviewSummary.HitChanceProb` and `NoVig`, so the Record Book has it after a settled
    week's odds are pruned.
- **What works around it:**
  - `betDevigEdge` in `internal/research/pricing.go` is a second de-vig. It uses the proportional method where the seam
    prefers Power, averages every two-way book instead of following the tiers, and pairs spreads without checking the
    line. For `+240` against `-300` the two methods alone give 28.2% and 26.7%. Its number sits on the same page as the
    Hit chance.
  - `pickSwap` gives the candidate its raw implied chance and multiplies it with the other legs' fair ones.
  - `ResolvePickHitPct`, `probToHitPct`, `rowHitProb`, and `buildSwapChancePreview` repeat the raw-price fallback that
    `HitChance` already did.
  - Views in `internal/web` call `parlay.ImpliedProb` directly in about 20 places for display.
- **Raw prices that are correct and stay:** the seam's own inputs, hold and price-tag math, the price spectrum,
  popularity sorting, and the Record Book's `vs odds` lift, which measures picks against the price actually paid.
- `leg-live-progress-block` already shows **Before** and **Now** percentages for a leg with live data.
- Pick board rows wrap their price in `data-live-key` so the browser can flash a change. The key must stay on the price.

### Before

```mermaid
flowchart LR
  ODDS["odds rows"] --> SEAM["ResolveFairRef + HitChance"]
  SEAM --> GOOD["slips, board, live, Versus, replay"]
  ODDS --> DUP["betDevigEdge: second de-vig"] --> BET["bet page Fair edge"]
  ODDS --> RAW["ImpliedProb in views"] --> MIX["swap sheet, X% implied labels"]
  ODDS --> BARE["formatOdds alone"] --> NONE["prices with no chance"]
```

## Approach

### After

```mermaid
flowchart LR
  ODDS["odds rows"] --> SEAM["analyzer: ResolveFairRef + HitChance<br/>the only source"]
  REPLAY["replayed HitChanceProb + NoVig"] --> SEAM
  SEAM --> REV["ReviewSlip, GradeLeg"]
  SEAM --> RES["FairProbResolver.HitChance (widened)"]
  SEAM --> COMB["CombineHitChances (extracted)"]
  REV --> PART["NEW: price-chance partial"]
  RES --> PART
  COMB --> PART
  PART --> ALL["every template with a price"]
  GUARD["NEW: two guard tests"] -.-> SEAM
  GUARD -.-> ALL
```

### Widen the seam

```go
// HitChance resolves one stored leg, with the same rules as ReviewSlip.
func (r *FairProbResolver) HitChance(leg db.Leg) HitChance

// CombineHitChances multiplies leg chances. NoVig is true only when every leg's is.
func CombineHitChances(chances []HitChance) HitChance

// HitChanceFromReplay rebuilds a chance saved by the Record Book replay.
func HitChanceFromReplay(prob float64, noVig bool, odds int) HitChance
```

- `ForLegs` becomes a loop over `HitChance`, so live progress and Versus keep their exact numbers. Resolving one leg
  directly also removes today's need to zero a candidate's ID.
- `BuildChanceBreakdown` uses `CombineHitChances` for its fair total, so a dock and a slip cannot disagree.
- No other package gets a fallback. An invalid `HitChance` means there is no chance to show.

### Close the bypasses

| Today | After |
| --- | --- |
| `betDevigEdge` | Deleted. The edge is the bet's `HitChance.Prob` minus the best price's implied chance, shown only when a real market reference exists, the same test `ComputeEV` uses. |
| Swap sheet candidate | Resolved with `FairProbResolver.HitChance` from the game's cached odds, so both sides are fair. |
| `ResolvePickHitPct` | Kept as whole-percent rounding and the `OTHER` rule over `HitChance`. |
| `probToHitPct`, `rowHitProb`, swap preview fallback | Read `Report.Hit` and drop their own fallback. |
| `X% implied` on slips, the board, and Build | Replaced by the leg's `HitChance`, which says `implied` only when it is. |

### The partial

`PriceChanceView` holds the price text, the chance text, and whether it is implied. It is built from an American price
and a `HitChance`, and does formatting only. The `price-chance` partial prints:

- `39%` then `+145` when `NoVig` is true.
- `41% implied` then `+145` when it is false.
- The price alone for an unpriced or `OTHER` leg, which prints a dash today.

The chance comes first because it is the part people can read. The pair never wraps apart, and an `aria-label` reads
both. Where a chance pill already sits in the same row, the partial takes `HideChance` so the number is not printed
twice; the guard test lists each use of it.

### Which chance a leg shows

```mermaid
flowchart TD
  START["a leg with a price"] --> LIVE{"Before and Now showing?"}
  LIVE -->|yes| NONE["price only; the live pair is the chance"]
  LIVE -->|no| SET{"settled?"}
  SET -->|no| REV["HitChance from the review or resolver"]
  SET -->|yes| ARCH{"replay cached?"}
  ARCH -->|yes| HIT["HitChanceFromReplay"]
  ARCH -->|no| IMP["resolver with no odds: implied, and labeled"]
```

A scheduled leg on a live slip has no **Before** and **Now** yet, so it shows its pre-game chance. A finished leg whose
live pair is gone shows `52% pre-game`, so it cannot be read as a result. A live slip's header keeps **Before** and
**Now** as its only chances.

`PickHitPct` is not used for display. It exists to judge Versus rules at pick time and does not record whether the
number was fair or implied.

A combined price shows `CombineHitChances` over its legs. Where only a combined or average price is stored, it shows
that price's chance labeled `implied`.

**One bet, many books.** A leg's chance does not change with the book. Book lists show the bet's `HitChance` once at the
top; each book's row keeps its own price labeled `implied`, which is the chance that price needs to break even.

### Where it goes

| Surface | Where its `HitChance` comes from |
| --- | --- |
| Best fits, game scripts, Auto-Finish legs | the board row's `Report.Hit` |
| Auto-Finish total, same-game pair, Build dock, pick dock | `CombineHitChances` over those legs |
| Pick-Em to parlay sheet | `FairProbResolver` over the odds the handler already loaded |
| Slip, locked, Versus, and share leg rows | the slip review, or the live evaluator's resolver |
| Versus standings and ticket headers | `CombineHitChances`; the `Hit` price becomes a pair too |
| Quick-add chips, sportsbook export, bet page | the review or resolver for that line |
| Home cards | `CombineHitChances` when the page has the odds loaded, else labeled implied |
| Record Book legs, highlights, worst beats, Versus history | `HitChanceFromReplay` |
| Weekly recap, average leg odds | the stored price, labeled implied |

`record.MemberBet`, highlight legs, `WorstBeat`, and Versus history gain the replayed chance from `LegSummaries`. A cold
replay cache falls back to the next source and never waits for a replay.

**The Fair price** in the Best Fits price bar gets its chance too, since `Fair +120` means little to most people.

### Keeping it that way

- `TestOnlyTheAnalyzerTurnsPricesIntoChances` parses the Go code. It fails when `parlay.DevigTwoWay` or
  `DevigTwoWayPower` is called outside `internal/analyzer`, or when `parlay.ImpliedProb` or `DecimalImpliedProb` is
  called outside a short list of files, each with its reason. No `internal/web` file is on that list; break-even chances
  for a single book's price come from an analyzer helper.
- `TestTemplatesPairEveryPriceWithAChance` scans the templates for odds and price fields printed outside `price-chance`.
  Hidden form inputs, `data-` attributes, and scripts do not count. It starts with a list of the templates not yet
  converted; each phase shortens the list and the last phase empties it.
- `TestTemplatesContainNoOneInCopy` grows to catch any "x in y" or "x times in y" chance in templates and in the docs
  glossary strings.

## Verification

- Standard suite: `go test -race ./... && golangci-lint run ./... && good-vibes docs lint`.
- **No drift in the seam:** existing analyzer, live, Versus, and replay tests pass with their expected numbers
  untouched.
- **Bet page agrees with itself:** on a bet with sharp, consensus, and two-way quotes, the edge equals the shown Hit
  chance minus the best price's implied chance. Two books at different spreads are never paired. With no market
  reference, no edge shows. The old expected values in `pricing_test.go` change only where the methods differ.
- **Swap sheet:** swapping a leg for the identical bet leaves the combined chance unchanged.
- **Same leg, same number:** one leg shows the same Hit chance on the board, Build, its open slip, its locked slip, the
  bet page, and the Record Book after its week's odds are pruned.
- **Combined:** `CombineHitChances` matches the breakdown's fair total, and one implied leg makes the total implied.
- **Honest labels:** a chance from a raw price always says `implied`. One from a Hit chance never does.
- **Live slips:** a live leg shows **Before** and **Now** and no third number. A scheduled leg beside it shows its
  pre-game chance, and a finished leg says `pre-game`.
- **Versus privacy:** hidden opponent rows gain no price, chance, or count before the reveal, and the existing Versus
  leak tests pass.
- **No new cost:** loading each changed page makes no odds API call and adds no query per leg.
- **Live flash:** a pick board price change still flashes only the price.
- **On a phone:** a person checks Best Fits, a Versus ticket, a live slip, the Pick-Em sheet, and Record Book legs at
  375px. Prices and chances stay on one line, names truncate first, and the add buttons keep their size.

## Risks

- **Crowded rows.** The percentage takes about five characters. Names already truncate, and the phone check covers the
  tightest rows. If one still breaks, stack the price under the chance rather than dropping either.
- **Numbers people know will move.** Bet page edges and swap previews change, and `X% implied` labels become slightly
  lower Hit chances. That is the fix, not a bug; the analyzer doc says which number is which.
- **A guard that is too loose or too noisy.** It matches known price field names, so a new field with an odd name could
  slip past. The shared type makes the right path the easy one.
- **Overlap.** `pick-conviction-and-reasoning` edits the same leg rows and needs `FairProbResolver.HitChance`, so it
  waits for this change.

## TODO

### Phase 1: One source for every chance

Complexity: medium (five packages give up their own fallback and must keep the analyzer's rules exactly)

Risk: medium (bet page and swap numbers change on purpose, while live, Versus, and replay numbers must not)

- [x] Add `FairProbResolver.HitChance`, `CombineHitChances`, and `HitChanceFromReplay`, route `ForLegs`,
      `BuildChanceBreakdown`, `ResolvePickHitPct`, `probToHitPct`, and `rowHitProb` through them, and resolve the swap
      sheet's candidate fairly, with table tests and unchanged live, Versus, and replay results.
- [x] Delete `betDevigEdge` and read the bet page's edge from the bet's `HitChance`, then add
      `TestOnlyTheAnalyzerTurnsPricesIntoChances` with its reasoned list, including the `internal/web` files Phases 2 to
      4 still have to convert. Update `docs/concepts/analyzer.md` and `docs/reference/odds-math.md`.

### Phase 2: Shared display, Build, and Pick-Em

Complexity: low (one partial and views that already hold a reviewed chance)

Risk: low (display only, with template and handler tests covering each surface)

- [x] Add `PriceChanceView` and the `price-chance` partial, use them for Best Fits, game scripts, Auto-Finish, the Fair
      price, the Build dock, the pick board, and the tray, and add `TestTemplatesPairEveryPriceWithAChance` with its
      list of unconverted templates. Extend `TestTemplatesContainNoOneInCopy` to the wider "x in y" wording.
- [x] Show the chance on each pick in the Pick-Em to parlay sheet from the odds already loaded, with handler tests.
      Update `docs/concepts/pick-em.md`.

### Phase 3: Slips, live, share, and bet sheets

Complexity: medium (one leg row has open, locked, live, finished, and hidden states that each choose a chance)

Risk: medium (touches shared slip rows and Versus tickets, where layout on a phone is checked by a person)

- [x] Use the partial on locked, live, finished, Versus, and share leg rows and on combined prices, following the flow
      above and the live rule, with handler tests for each state and the Versus leak tests passing. Update the live and
      settled card rules in `docs/concepts/slips.md`.
- [x] Convert quick-add chips, book snapshots, research prices, the sportsbook export list, and home cards, with handler
      tests.

### Phase 4: Record Book and recap

Complexity: low (threads a value the Record Book already loads into existing views)

Risk: low (read-only pages with handler tests, and a cold cache falls back to a labeled implied chance)

- [x] Carry the replayed chance onto member bets, highlight legs, worst beats, and Versus history, and render the
      partial there, on average leg odds, and in the weekly recap, with tests that include a pruned week and a cold
      replay cache. Empty both guard tests' lists of unconverted files. Update `docs/concepts/record-book.md`.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-6
- [x] Phase 3 review: claude@claude-sonnet-5-6
- [ ] Final review: claude@claude-sonnet-5-6
