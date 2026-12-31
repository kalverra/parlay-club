# Design: Earn the Good Price tag

## Key decisions

**Approach:** Keep the four-row score, the three tags, and the base of 90, and decide the tag from which rows fired
instead of from cutpoints on the summed score.

- A measured two-way hold stays a scoring row (`hold_drag`, −2 per point over the 5% line, cap −25).
- An estimated baseline hold becomes a different, note-only row (`hold_drag_est`, impact 0). It never moves the score or
  the tag.
- `Good Price` needs a positive measured row (`price_best`, `price_good`, or `key_good_side`) and a score of 88 or
  higher, where the score now sums measured rows only.
- `Rip Off` needs a material measured negative: `chalk_tax`, `price_poor`, a measured `hold_drag` of 3 or more points
  over the line (about 8% hold), or two or more negative rows.
- Everything else is `Fair Price`, and its receipt says what was not measured.

**Ruled out:**

- Moving the cutpoints only. `Good Price` gets rarer but still rests on nothing.
- A fourth "no market read" tag. Fair plus the existing note says the same thing.
- Requiring zero negative rows for `Good Price`. Measured over the archive that leaves 55 legs, which is too empty to be
  a tag people ever see.

**Touches:** `internal/analyzer` (rows, tag decision, verdicts, `Facts`, catalog), every reader of the tag or the leg
score (board highlights and pools, the Signals `Good Price` tab, the optimizer, research labels, the Record Book,
replay, web copy, eval policies, the market-eval snapshot version), the analyzer docs, and the glossary's `Price tag`
and `Signal` entries.

**Must not change:** Hit chance, the fair reference, expected value, the construction linter, sweat pacing, which legs
get a tag at all, the Parlay grade's own rows and letter bands, and `baselineHold` as the ticket-hold estimate behind
`LegHold` and the Parlay grade's vig stack.

**Done when:** no leg can be `Good Price` without a positive measured row, no leg can be `Rip Off` on an estimated hold
alone, the archive re-run reports the new mix and payout for each tag plus the new Parlay letter mix, and every
surface's copy matches the new rule.

## Context

`GradeLeg` resolves a fair reference, then `gradeValue` builds rows and a score for one leg. `BuildMarketQuotes` is the
only source of measured hold: `MarketQuote.HoldPct` is the median two-way overround at the leg's exact line, and 0 when
no book quoted both sides. `baselineHold` fills that gap with a per-market guess, and today that guess scores like a
measurement.

```mermaid
flowchart LR
  ODDS["Cached pre-kickoff odds"] --> QUOTES["BuildMarketQuotes<br/>median implied, measured hold, book count"]
  QUOTES --> ROWS["gradeValue rows<br/>chalk, hold drag, key number, price vs. median"]
  BASE["baselineHold guess"] --> ROWS
  ROWS --> SCORE["Score = 90 + sum of impacts"]
  SCORE --> TAG["Cutpoints 88 / 85"]
  TAG --> SURF["Tag, verdict, and Facts on every surface"]
  SCORE --> PARLAY["Parlay grade leg average"]
  SURF --> REPLAY["Record Book replay"]
  SURF --> SNAP["Market-eval snapshot (SnapshotVersion)"]
```

Constraints that shape the change:

- `Score == 90 + Σ Rows.Impact` is a held invariant, and a zero-impact row keeps it true.
- Row codes are stable strings that receipts, the catalog, and the in-app guide key off. `Catalog()` is the single
  source for the guide, so copy and math cannot drift.
- `Facts()` returns up to three rows that moved the score, or the single informational row when none did. Two
  informational rows on one leg (no market read and a guessed hold) is a new case.
- The analyzer is pure and deterministic. Nothing here may read a clock, the network, or the database.
- Only `internal/analyzer` turns prices into chances, and a guard test enforces it.
- No Price tag is stored on a leg. The Record Book replays settled slips through the same rules, so history moves with
  this change and nothing needs migrating.
- Two caches hold tag or score output: the in-memory replay cache, which a deploy clears, and the persisted market-eval
  snapshot, which is keyed by `eval.SnapshotVersion` and must be bumped.
- The threshold is the whole ballgame. On archived main lines with a market read, treating a measured hold of 7% or more
  as material makes 84% of them `Rip Off`; treating 8% or more makes about 3%. Measured-hold legs cluster at 6.5% to
  7.5%.

## Approach

### Rows

`holdDragRow` splits in two. The measured row keeps the current code, label, and points. The estimated row gets a new
stable code and never scores.

```go
const (
    explanationHoldDrag    = "hold_drag"     // measured two-way hold, scores
    explanationHoldDragEst = "hold_drag_est" // baseline guess, impact 0
)
```

The estimated row's detail keeps saying the number is a guess and adds that it does not move the tag, so a receipt never
reads like a verdict it cannot back. `baselineHold` itself is untouched: `LegHold` and the Parlay grade's vig stack
still use it for ticket hold.

`Facts()` returns moving rows by absolute impact first, then informational rows in order, capped at three. A leg with no
market read and a guessed hold now shows both notes instead of only the first.

### Tag decision

The cutpoint function becomes an evidence decision over the rows. `Score` still starts at 90 and sums impacts, and the
estimated row contributes nothing.

```go
const (
    valueGoodMinScore      = 88 // measured-only score a Good Price leg must clear
    valueRipOffHoldPoints  = 3  // measured hold points over the 5% line that count as material
)

func valuePriceTag(score int, rows []Explanation) PriceTag {
    positive, negatives, material := false, 0, false
    for _, row := range rows {
        switch row.Code {
        case explanationPriceBest, explanationPriceGood, explanationKeyGood:
            positive = true
        case explanationChalkTax, explanationPricePoor:
            material, negatives = true, negatives+1
        case explanationKeyBad, explanationPriceShort:
            negatives++
        case explanationHoldDrag:
            negatives++
            if holdPoints(row) >= valueRipOffHoldPoints {
                material = true
            }
        }
    }
    switch {
    case material || negatives >= 2:
        return PriceTagRipOff
    case positive && score >= valueGoodMinScore:
        return PriceTagGood
    default:
        return PriceTagFair
    }
}
```

The three outcomes cannot collide in practice: every material negative costs at least 5 points, and the largest positive
row is 4, so a material leg lands under 88 anyway. Checking `Rip Off` first keeps that explicit.

`holdPoints` reads the measured row's impact (−2 per point over), so the materiality threshold and the row's points
cannot disagree.

### Before

```mermaid
flowchart TD
  ROWS["Rows"] --> SUM["Score = 90 + sum of every row,<br/>measured or guessed"]
  SUM -->|"88 or higher"| G["Good Price"]
  SUM -->|"85 to 87"| F["Fair Price"]
  SUM -->|"84 or lower"| R["Rip Off"]
```

### After

```mermaid
flowchart TD
  ROWS["Rows"] --> MEAS["Measured rows"]
  ROWS --> EST["hold_drag_est<br/>impact 0"]
  MEAS --> POS["Positive row?"]
  MEAS --> NEG["Material negative,<br/>or two negatives?"]
  NEG -->|"yes"| R["Rip Off"]
  POS -->|"yes and score 88+"| G["Good Price"]
  POS -->|"no"| F["Fair Price"]
  NEG -->|"no"| F
  EST -. "receipt note only" .-> F
```

### Verdicts and catalog

`valueVerdicts` keys on the tag and the row with the largest absolute impact, so it needs entries for the new state: a
`Fair Price` leg with no moving rows must not read "Fair price. Fair fight." It reads that nothing was measured against
this price. The `Fair Price` fallback splits into "nothing measured" and "measured, nothing wrong", and the
`hold_drag_est` note never becomes the deciding row for a verdict, because its impact is zero.

`Catalog()` gets a `hold_drag_est` entry with points `0`, a `hold_drag` rule that says measured only, and a
`value_grade` section rule that states the evidence rule instead of the cutpoints.

### Surfaces

- **Board.** Highlights, Quick Picks, and the optimizer prefer `Good Price` pools and widen to `Fair Price` to fill,
  never `Rip Off`. `Good Price` becomes rare, so those pools run mostly on `Fair Price`. Nothing in them should need a
  new rule, but each needs a check that it still fills and still refuses `Rip Off`.
- **Signals.** The `Good Price` tab reads the tag, so it shrinks with the tag. Its copy must stop naming a score.
- **Research.** `PriceLabel` and the price spectrum read the tag and the score and need no rule change.
- **Record Book.** Member tags count decided `Good Price`, `Fair Price`, and `Rip Off` legs. The rules stay; the sample
  sizes move, so `Natural` (3+ decided `Rip Off` legs) becomes harder to earn.
- **Replay.** Recomputes on read. The in-memory cache clears on deploy.
- **Eval.** `eval.SnapshotVersion` bumps so a stale market-eval snapshot is never served. Policies keyed on `Good Price`
  keep printing with fewer or zero slips.
- **Parlay grade.** The leg average rises because guessed hold no longer subtracts. Rows and letter bands stay as they
  are; the measurement reports the new letter mix and names a follow-up change if the mix collapses upward.

## Verification

- **Unit:** measured versus estimated hold rows and their impacts; the tag decision at each boundary (positive row at 87
  and 88, chalk alone, `price_poor` alone, measured hold at 2 and 3 points over, two stacked negatives, a positive row
  beside a material negative); the score invariant with a zero-impact row present; `Facts()` with two informational
  rows; verdict copy for the nothing-measured `Fair Price`; catalog entries for both hold rows and the section rule.
- **Surfaces:** highlights, Quick Picks, the Signals `Good Price` tab, and the optimizer still fill from `Fair Price`
  and never emit `Rip Off`; Record Book tags and transparency rows still aggregate; a replay of a settled slip reports
  the new tags; no analyzer guard test regresses.
- **Archive, before and after:** run `go run ./cmd/eval --db <prod clone> --format text` and compare
  `PRICE TAG PAYOUT EFFICIENCY`, `PARLAY GRADES`, and `POLICY BACKTESTING`. Baseline from the 2026-12-29 prod clone
  (weeks 7–17): `Good Price` 5,230 legs at −4.6% ROI, `Fair Price` 17,474 at −6.0%, `Rip Off` 36,612 at −12.6%; Parlay
  letters on 8,750 synthetic slips A 2,817, B 5,702, C 228, D 3.
- **Expectation from simulation of this rule:** `Good Price` near 1% of all archived legs and near 6% of main lines with
  a market read; `Rip Off` near 17% of all legs, about two thirds of it chalk. If the after run differs by more than a
  point or two, say so in the handoff rather than tuning the constants to hit the number.
- **Standard:** `go generate ./...`, `golangci-lint run ./...`, `go test ./...`.

## Risks

- **Shelves run dry.** Highlights, Quick Picks, the Signals tab, and the optimizer lean on `Good Price` legs. A shelf
  that stops filling is a follow-up change about the shelf, not a reason to loosen the tag; note it in the handoff.
- **Parlay letters drift upward.** Ticket grades average leg scores, and guessed hold no longer subtracts. The letter
  mix is measured; retuning bands is out of scope, so the handoff names a follow-up if the mix collapses.
- **Stale snapshots.** A served market-eval report with old tags would contradict the live app. Bumping
  `eval.SnapshotVersion` prevents it; a test should pin the new version.
- **Readers misread a thinned eval.** Policy rows keyed on `Good Price` will show few or zero slips. They still print,
  and the handoff records the sample counts.
- **Copy drift.** The guide, the docs, the glossary, and receipts all state the rule. `Catalog()` keeps the guide
  honest, but the docs and the web help copy need the same change in the same phase.
- **History moves.** Record Book tags and per-tag charts change for settled slips on the next replay. That is expected,
  and the handoff should say so.

## TODO

### Phase 1: Decide the tag from evidence

Complexity: medium (one analyzer seam, but the row split, the tag decision, the verdict table, `Facts`, and the catalog
all have to agree on what counts as measured).

Risk: medium (the leg score feeds every surface and the Parlay grade, and the analyzer's own tests cover the rules but
not the archive payout effect).

- [x] Split the hold row into a scoring measured `hold_drag` and a note-only `hold_drag_est` (new stable code, impact 0,
      detail that says the number is a guess and does not move the tag); leave `baselineHold` and `LegHold` alone; make
      `Facts()` return moving rows first and then informational rows, capped at three, so a leg can show both "no market
      read" and "hold is a guess"; update the analyzer tests for rows, impacts, the score invariant, and `Facts()`.
- [x] Replace the cutpoint function with the evidence decision (`valueGoodMinScore`, `valueRipOffHoldPoints`, `Rip Off`
      checked first), rework `valueVerdicts` and the fallbacks so a nothing-measured `Fair Price` says so, update
      `Catalog()` with both hold rows and the new section rule, and update the analyzer copy tests.
- [x] Docs: rewrite the Price tag section of `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, rewrite
      the glossary `Price tag` entry and the `Signal` entry's `Good Price` definition, and update the Price tag answers
      in the web docs copy so no surface still states cutpoints or a score.

### Phase 2: Make every reader follow the new rule

Complexity: medium (many readers of the tag and the score across board, record, replay, research, and eval, each with
its own fallback behavior to confirm).

Risk: medium (shelf fill, replay output, and the snapshot version are only partly covered by tests, and a mistake shows
up as an empty shelf or a stale report rather than a failure).

- [x] Check the board readers (highlights pools, Quick Picks, the Signals `Good Price` tab, the optimizer, the explore
      tag filter) against the new tags, fix any surface that hard-codes the old score or cutpoints or that now reads a
      score in its copy, and pin with tests that each pool still fills from `Fair Price` and never emits `Rip Off`.
- [x] Bump `eval.SnapshotVersion` so no stale market-eval snapshot is served, keep policy rows printing when a
      `Good Price` policy finds no legs, confirm a replayed settled slip reports the new tags in the Record Book, and
      update the affected record, replay, eval, and web tests.

### Phase 3: Measure the archive before and after

Complexity: low (one offline command run twice and a written comparison, with no code paths to reason about).

Risk: low (nothing ships from this phase, and a mistake is a wrong number in a handoff that the tests do not depend on).

- [x] Run `go run ./cmd/eval --db <prod clone> --format text` before and after the change and write the new tag mix,
      per-tag decided legs and ROI, Parlay letter mix, and `Good Price` policy sample counts into the phase handoff;
      name any follow-up the numbers call for (Parlay letter bands, a shelf that stopped filling) without implementing
      it.

## Reviews

- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
