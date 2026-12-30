# Design: Record the book's real ticket odds, not ours

## Key decisions

**Approach:** Store where each price came from on the wager row, store 0 odds when the member does not know the price,
and teach the one P/L function what 0 means. Capture the straight-math baseline as one number plus a key naming the
ticket it was computed for. We ruled out a separate "verified" flag beside a made-up price, because every reader would
then have to remember to check it.

**Touches:** the `wagers` table, `internal/parlay`, `internal/slips`, `internal/record`, `internal/bankroll`, and the
**My wager** dialog. Prices on existing rows, the 2% receipt threshold, payout previews, and placement snapshots do not
change.

**Done when:** opening and saving the dialog without typing a price can no longer store one, an unknown-price win shows
as $0 with a prompt rather than a loss or a made-up profit, and a saved receipt reads the same after quotes move or the
week's odds are pruned.

## Context

- `wagers` is keyed by `(slip_id, user_id)`, with `odds INTEGER NOT NULL` and no check. `UpsertWager` is its only
  writer, called by `slips.Service.SetWager` and the sandbox history seed.
- `wagerViewWithPrefill` (`internal/web/slips.go`) fills odds from `prefillWagerOdds`, and rebuilds the receipt's
  baseline on every view through `straightCombinedDecimal`.
- `straightCombinedDecimal` falls back twice without saying so: `MatchBookOdds` may return the same bet at a different
  line, and an unquoted leg uses its stored price.
- `parlay.WagerPL` settles P/L for `internal/record/record.go`, `internal/record/versus.go`,
  `internal/bankroll/math.go`, and `internal/bankroll/limits.go`.
- `AmericanToDecimal(0)` is 0, and `NetProfit` at decimal 0 is minus the whole outlay. Today an unpriced **win** would
  score as a full loss.
- The dialog closes on the `wager-saved` event, so a warning rendered after a save is never seen.
- `syncWagerBankroll` (`web/static/app.js`) recomputes the suggested stake from the odds input.
- Migration `0053` sits uncommitted in the working tree, so take the next free number when this starts.

### Before

```mermaid
flowchart LR
  LEGS["Slip legs and current quotes"] --> STRAIGHT["straightCombinedDecimal<br/>silent fallbacks"]
  STRAIGHT -->|"prefills the odds input"| FORM["slip-wager form"]
  FORM --> ROW[("wagers: odds")]
  ROW --> PL["parlay.WagerPL<br/>Record Book, bankroll"]
  ROW --> RECEIPT["Haircut receipt"]
  STRAIGHT -->|"rebuilt every view"| RECEIPT
```

## Approach

### After

```mermaid
flowchart LR
  LEGS["Slip legs and current quotes"] --> STRAIGHT["straightTicket (changed)<br/>decimal, fully quoted or not, key"]
  STRAIGHT -->|"reference line only"| FORM["slip-wager form<br/>empty odds, or price unknown"]
  FORM --> SET["Service.SetWager<br/>decides source and baseline"]
  STRAIGHT -->|"baseline when fully quoted"| SET
  SET --> ROW[("wagers: odds, price_source,<br/>straight_decimal, straight_key")]
  ROW --> PL["parlay.WagerPL<br/>unpriced win is 0 (changed)"]
  ROW -->|"book price and matching key"| RECEIPT["Haircut receipt"]
```

### Stored state

```sql
ALTER TABLE wagers ADD COLUMN price_source TEXT NOT NULL DEFAULT 'legacy'
  CHECK (price_source IN ('legacy', 'book', 'unknown'));
ALTER TABLE wagers ADD COLUMN straight_decimal REAL;
ALTER TABLE wagers ADD COLUMN straight_key TEXT NOT NULL DEFAULT '';
```

| Source | Odds | Meaning |
| ------ | ---- | ------- |
| `legacy` | as saved | Saved before we asked. Counts in P/L, makes no haircut claim |
| `book` | typed | The member's price, before any boost |
| `unknown` | 0 | The member said they do not know it |

```mermaid
stateDiagram-v2
  [*] --> book: typed a price
  [*] --> unknown: ticked "I don't know the price"
  unknown --> book: adds the price later
  book --> unknown: ticks the box
  legacy --> legacy: saves with the same odds
  legacy --> book: enters different odds
  legacy --> unknown: ticks the box
```

A legacy row saved with the same odds stays `legacy`. The form shows the old price in the input, so an unchanged save
says nothing about whether anyone checked it. `UpsertWager` turns an empty source into `legacy`, and the sandbox seed
sets `book`.

### Saving

`WagerInput` gains `PriceUnknown bool`, `StraightDecimal float64`, and `StraightKey string`. The handler computes the
last two, because it owns the cached week odds. `SetWager` reads the existing row inside its transaction and decides:

- **Price:** `PriceUnknown` stores odds 0 and ignores the odds input. Otherwise the current validation applies. A blank
  price returns the new `ErrWagerPriceMissing`: "type the price your book showed, or tick I don't know the price".
- **Baseline:** keep the stored one when its key matches the new key and it has a value. Otherwise store the new one, or
  `NULL` when it is not fully quoted. So adding the price on Monday to a wager logged on Sunday keeps Sunday's baseline.

Replace `straightCombinedDecimal` with `straightTicket`, which returns the decimal, whether it is fully quoted, and the
key. Fully quoted means the wager's book matched every counting leg at that leg's own line (`db.SameLine`). The key is
the normalized book plus each leg's ID and line in leg ID order. It covers voided legs too, so a later void does not
change the ticket's identity. Versus uses the viewer's own legs, as today.

### Settling an unknown price

`parlay.WagerPL` returns 0 for a win whose decimal is 1 or less. All four callers get the rule without a change of their
own. Losses still subtract the full outlay, and pushes and voids stay as they are.

Count the affected wins so screens can explain the gap:

- `record` adds `UnpricedWins` to the Co-Op and Versus member stats. Under Dollar P/L the member card adds "1 win is
  waiting on its price", and the group table marks the figure with the same text as its title.
- `bankroll.Balance` adds `UnpricedWins`. `/bankroll` shows the same line under settled P/L.
- The count includes only graded wins with odds 0, never open or lost wagers.

A win at $0 returns the stake to the available balance and leaves out the profit and any fee until the price is added.

### The dialog

- **Odds input:** empty for a new wager, labeled "Price before boost". Stake, book, and boost still prefill.
- **Reference line** under it: "Our math for these legs: +512 (16%)", using the `price-chance` partial. When legs share
  a game, add "Books usually pay less when legs share a game." Name the book the quotes came from.
- **Unknown price:** a checkbox, "I don't know the price". Ticking it disables the odds input. Saved, the form shows
  "Price unknown. Add it any time so a win counts.", shows "–" for return and profit, and `formatWagerSummary` gives
  "$10, price unknown".
- **Boosted-price hint:** when boost is above 0 and the typed price beats the reference, show "That beats straight math.
  Is it the boosted price? Type the one before the boost." It updates as they type and never blocks a save. The form
  carries `data-straight-decimal` for it.
- **Legacy row:** the odds stay in the input with "Saved before we asked for the book's price. Fix it if it's off."
- **Suggested stake:** the server and `syncWagerBankroll` use the reference price when the odds input is empty or
  disabled, so the suggestion does not jump.
- **No script:** the server ignores odds when the box is ticked and rejects a blank price otherwise. Only the hint and
  the disabled input need JavaScript.

### The receipt

Show it only when the source is `book`, `straight_decimal` is set, the stored key matches the ticket's current key, and
the slip still has two counting legs in one game. `EvaluateSGPHaircut` and the receipt copy do not change.

### Rejected

- **Making `odds` nullable.** SQLite would need a table rebuild on live rows, and 0 already means "no price" in this
  code.
- **Marking old rows that equal straight math.** Their quotes are gone, so that would be a guess about someone's record.
- **A partial baseline with a "mostly quoted" label.** A mixed-book number is what made today's receipts untrustworthy.

## Verification

- **Migration:** existing rows keep every value and read back as `legacy` with no baseline. The check rejects another
  source.
- **State table:** a `SetWager` test for each arrow in the state diagram, plus blank and invalid prices.
- **Baseline:** save, move the quotes, reopen: same receipt. Save, prune the week's odds, reopen: same receipt. Save
  unknown, move quotes, add the price: the first baseline is kept. Change the book or a leg: recaptured or cleared. One
  leg quoted at another line, or not at all: no baseline and no receipt.
- **P/L:** with odds 0, a win gives 0, a loss gives minus stake and fee, and a push or void matches today. Run it
  through the Record Book, Versus, bankroll balance, and loss limits. Every existing P/L test passes unchanged.
- **Counts:** `UnpricedWins` counts one graded unknown win, and none for unknown losses, open slips, or priced wins.
- **Dialog:** a new form has an empty odds input and shows the reference with its percent. Saving it untouched answers
  422 and writes no row. Rewrite `TestMyWagerZeroTypingPrefillAndPlacedRefresh` to expect stake and book prefilled and
  odds empty.
- **Privacy:** group isolation and share-page tests still pass, and no share page renders a wager.
- **By hand at 375px:** log a priced wager, a boosted one that triggers the hint, and an unknown one. Then add the price
  to the unknown one, in a light and a dark theme.
- **Standard:** the `good-vibes.toml` verify checks.

## Risks

- **Members stop logging.** One more typed number is real friction. Compare `save-wager` taps with `open-wager` taps in
  the activity logs for two weeks on each side of the release.
- **"I don't know" becomes the default tap.** Watch the share of `unknown` rows. If most new wagers use it, the prompt
  is asking at the wrong moment.
- **Fewer receipts.** Requiring every leg quoted at its own line will hide some honest cuts. That is the chosen trade.
  Check how many new same-game wagers have a baseline after two weeks.
- **Rollback.** An older revision would score an unpriced win as a loss until it rolls forward. The stored rows stay
  correct, because P/L is computed on read.
- **Overlap.** `slip-builder-redesign` also edits `web/static/app.js` and `partials.html`, in the picks sheet rather
  than this dialog. Expect merge conflicts, not design conflicts.

## TODO

### Phase 1: Store where the price came from

Complexity: medium (one rule for a missing price has to hold in the store, service, P/L, Record Book, and bankroll)

Risk: high (a migration on real rows and the function behind every member's P/L)

- [ ] Add the migration and `db.Wager` fields, carry them through every wager query, and set the sandbox seed to `book`.
      Test the migration and round trip, and update `docs/reference/schema.md`.
- [ ] Make `parlay.WagerPL` return 0 for an unpriced win, count `UnpricedWins` in `record` and `bankroll`, and show the
      waiting-on-its-price line on the member, group, and bankroll screens. Update `docs/reference/odds-math.md`,
      `docs/concepts/record-book.md`, and `docs/concepts/bankroll.md`.
- [ ] Add `PriceUnknown`, the source rules, and `ErrWagerPriceMissing` to `SetWager`, with a test for each state change.
  The current form keeps working until phase 2.

### Phase 2: Ask for the book's price

Complexity: medium (server defaults, form state, and the stake suggestion have to agree with no price typed)

Risk: medium (script behavior is only partly covered, and extra friction could cost logged wagers)

- [ ] Replace the odds prefill with the empty input, reference line, unknown-price checkbox, legacy note, and unknown
      summary. Rewrite the prefill tests and the Wagers section of `docs/concepts/slips.md` and
      `docs/reference/routes.md`.
- [ ] Add the boosted-price hint, the disabled input, and the reference-price fallback for the suggested stake to
      `app.js`. Assert the script contract in `static_test.go` and do the phone check.

### Phase 3: Freeze the receipt's baseline

Complexity: medium (capture, keep, and clear rules depend on the book, legs, and quotes at save time)

Risk: medium (a wrong baseline makes a false claim about a sportsbook, though it changes no money figure)

- [ ] Replace `straightCombinedDecimal` with `straightTicket`, pass the baseline and key through `SetWager` with its
      keep and clear rules, and read the receipt from the stored row. Cover the baseline cases above, and update the SGP
      haircut section of `docs/reference/odds-math.md`.
