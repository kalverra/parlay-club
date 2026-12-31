# Design: Replace the Parlay grade with the book's cut and one callout

## Key decisions

**Approach:** Each `LegReport` carries its own cut. The ticket's cut is the product of its legs' cuts, and a separate
rule picks at most one callout. The old grade shrinks to a hidden build score that only ranks suggestions.

- The cut is the number behind today's vig stack. Its math does not change; it only stops being hidden.
- The callout order is fixed: first Red finding, then the worst `Rip Off` leg, then bloat. Nothing else fires one.
- `one_game_pile` and `same_game_parlay` move from Yellow to a new quieter level, Note.
- Process vs. Outcome reads "did a callout fire?" instead of a letter.

**Ruled out:**

- A new letter curve, or a letter for the cut. Neither can be explained in one sentence.
- Coloring the cut. It mostly follows leg count, so a red cut would scold people for long parlays.
- Making the typed sportsbook price part of the cut. `record-real-wager-odds` settles that price first.
- Deleting the numeric score. Highlights, the optimizer, and starter bases sort by it.

**Touches:** `internal/analyzer`, `internal/web` with its templates, `internal/board`, `internal/research`,
`internal/replay`, `internal/record`, `internal/eval`, `cmd/eval`, the grading guide, the docs, and the glossary.

**Must not change:** Hit chance, Price tags, expected value, pacing, when any construction rule fires, the numeric
result of `ScoreParlay` and `TicketHoldPct`, and which legs Quick Picks, Finish my slip, and starter bases return.

**Done when:** no page prints a Parlay letter or score; every ticket with a priced leg shows its cut; a slip with no
problem shows no verdict; a Versus player never sees another player's leg through the cut or callout; suggestion output
is the same before and after; and the replayed clone reports cut bands and a callout rate near 2 in 31 slips.

## Context

`ReviewSlip` returns a `SlipReview` with `Legs`, `Parlay`, `Pacing`, and `Lints`. `ParlayGrade` holds `Letter`, `Score`,
`Verdict`, and `Rows`. The cut already exists as `TicketHoldPct`, which returns a fraction, not a percent, and only
reaches the user as the vig stack penalty.

### Who reads the grade today

```mermaid
flowchart LR
  RS["ReviewSlip"] --> PG["ParlayGrade<br/>letter, score, verdict, rows"]
  PG -->|"letter, rows"| WEB["parlay-grade partial<br/>slip, tray, Build cards"]
  PG -->|"score; letter as 'was it graded?'"| BOARD["highlights, optimizer,<br/>starter bases"]
  PG -->|"letter change text"| FIT["research FitImpact"]
  PG -->|"letter, score"| REPLAY["replay summaries"]
  REPLAY --> REC["Process vs. Outcome, matrix chart,<br/>transparency, recap, slump nudge"]
  PG -->|"letter"| EVAL["market report, cmd/eval"]
```

Constraints:

- The analyzer is pure: no I/O, clock, or network. All user-facing sentences come from it, and a test keeps literal
  grading copy out of templates.
- `Catalog()` drives `/docs/grading`, so every code and anchor the engine emits needs an entry.
- `ReviewedSlip.ForViewer` filters `Legs` and `Lints` but leaves `Parlay` and the leg reports on the whole slip. That
  was safe for a letter. It is not safe for anything that names legs.
- `LintGreen` is `0` and the zero value. Findings sort by severity, highest first.
- Yellow findings subtract points in the optimizer, so a rule that leaves Yellow must still count there.
- Nothing here is stored on a slip. The Record Book replays, so history follows the new rules with no migration. The
  market report snapshot is stored and keyed by `eval.SnapshotVersion`.
- This change starts after `earned-price-tags`, so `Rip Off` always means a measured problem, including heavy chalk.

## Approach

### Types

```go
// LegCut is the share of a fair payout the book keeps on one leg.
type LegCut struct {
    Known   bool    // the leg has a price and a hold, measured or typical
    Guessed bool    // no two-way price, so a typical hold stands in
    Share   float64 // 1 - fair*decimal; may be below zero
}

// BookCut is what the book keeps across a ticket.
type BookCut struct {
    Has      bool
    Share    float64  // 0..1, floored at zero
    Dollars  int      // per $100
    Costly   []LegCost // up to three legs, costliest first
    Headline string   // "Book keeps about $17 of every $100"
    Short    string   // "Cut ~$17"
    Notes    []string // guessed legs, skipped legs, same game
}

// Callout is the one problem worth raising. The zero value means none.
type Callout struct {
    Code, Title, Detail string
    LegIDs              []int64
}

// BuildScore ranks suggestions. No surface shows it.
type BuildScore struct {
    Scored bool // at least one leg had a Price tag
    Score  int
    Bloat  bool
}
```

`LegReport` gains `Cut LegCut`. `SlipReview` gains `Cut` and `Callout`. `ParlayGrade` stays beside them until the last
phase, when `BuildScore` replaces it.

### The cut

`ReviewSlip` fills each `LegReport.Cut` with the same `LegHold` and `fairEstimate` calls `ticketHoldStats` makes. The
ticket is `1 - Π(1 - leg.Share)` over known legs. Because the parts live on the reports, a smaller set of legs can be
re-totaled without the games map.

| Case | What shows |
| ---- | ---------- |
| Every leg measured | `Book keeps about $17 of every $100` |
| Some legs guessed | Same line, plus a note: "2 legs use a typical cut because no book showed both sides." |
| A priced leg has no hold estimate (such as `OTHER`) | Left out, plus a note: "Not counting 1 leg we can't price." |
| Share rounds below $1, or is negative | `Book keeps less than $1 of every $100`. Never say the ticket beats the book |
| Two or more legs in one game | Note: "Books pay less on same-game combos, so the real cut is probably higher." |
| No known leg | `Has` is false and the chip hides |

`TicketHoldPct` treats a leg without a hold as costing nothing, so it equals `Share` before the floor. A test holds the
two together.

### The callout

```mermaid
flowchart TD
  S["Reviewed slip"] --> R{"Any Red finding?"}
  R -->|"yes"| R1["First Red finding, slip order"]
  R -->|"no"| P{"Any Rip Off leg?"}
  P -->|"yes"| P1["Lowest leg score, then slip order.<br/>Says how many others there are"]
  P -->|"no"| B{"Bloat?"}
  B -->|"yes"| B1["Long build, thin payout"]
  B -->|"no"| N["No callout, and no praise"]
```

The codes are `callout_conflict`, `callout_rip_off`, and `callout_bloat`. The title names the leg or problem, and the
detail gives the reason and one thing to change. A `Rip Off` callout reuses the leg's own verdict. A Red finding shown
as the callout is dropped from the construction tags on that surface, so nobody reads it twice. Other Red findings keep
their tags.

### Note severity

`LintNote LintSeverity = -1` sorts after Green and leaves Green as the zero value. `one_game_pile` and
`same_game_parlay` use it, keep their codes, triggers, and anchors, and lose the scolding copy: `same_game_parlay` no
longer tells people to split across games. Notes render in neutral colors.

The optimizer has its own count of Yellow findings. It counts Note findings the same way, in both the pair tables and
the final scoring, so its ranking does not move.

### Per-viewer slips

`ForViewer` also narrows `Review.Legs` to the viewer's legs and rebuilds `Cut` and `Callout` from what is left. Callers
that read whole-slip leg reports through `ForViewer` must be checked. Every Versus surface goes through `ForViewer`
before and after reveal, because each player holds a separate ticket. A viewer with no legs gets no cut and no callout.
Co-Op keeps showing the whole shared ticket.

### Surfaces

One partial, `ticket-check`, replaces `parlay-grade` everywhere: a neutral cut chip that opens a receipt, and a callout
line under it when there is one.

- **Receipt.** A 100-wide bar with the book's part filled in, then the headline, the costliest legs, one comparison ("A
  single -110 bet: about $5"), and the notes. The bar has a text label for screen readers.
- **Slip panel and tray.** The chip takes the letter's place in the `slip-review-tags` strip. The callout gets its own
  short line, visible without a tap.
- **Quick Picks, Finish my slip, starter bases, stacks.** The `Short` chip only. Their `Reason` text stops using the
  grade verdict and uses the cut headline.
- **Research fit text.** "Your slip goes from Grade B to Grade A" becomes "Book's cut goes from about $14 to about $17
  of every $100". It has no positive tone, and it hides when the dollars do not change.
- **Grading guide.** The Parlay grade section becomes "Book's cut and callouts" at `#ticket-cost`. An empty
  `#parlay-grade` target stays beside it so old links land in the right place.

### Record Book

| Today | After |
| ----- | ----- |
| `ClassifyProcessResult(letter, result)` | `ClassifyProcessResult(checked, flagged, result)`; an unchecked slip stays unclassified |
| Clean Hit, "Good build, and it paid." | "Nothing flagged, and it paid." |
| Tough Beat, "Good build, didn't land." | "Nothing flagged, and it missed. Most parlays do." |
| Total Bailout, "Shaky build, but it hit." | "We flagged a problem, and it hit anyway." |
| Book Donation, "Shaky build, and it didn't land." | "We flagged a problem, and it missed." |
| "By Parlay grade" rows A–F | "By book's cut" rows: under $10, $10–19, $20–29, $30 and up |
| Matrix chart: x is the score, split at 73 | Two columns, flagged and not flagged; position inside a column is the cut |
| `Parlay A` pill | `Cut ~$17` chip, plus the outcome stamp |
| Slump nudge: "Clean A/B builds … brutal luck, not bad math" | "Nothing flagged on these. Every leg has to win, and that's hard." |

`SlipReviewSummary` swaps `ParlayLetter` and `ParlayScore` for `Checked`, `CalloutCode`, and the cut share. Stable
outcome keys (`clean_hit` and the rest) do not change, so styles and links keep working.

### Market report

The A–F table becomes the same four cut bands over the same sampled slips, in `cmd/eval`, the JSON, and the web page.
The sampler and its seeds stay, so the slip count still totals 8,750 on the 2026-12-29 clone. `SnapshotVersion` goes up
by one from whatever `earned-price-tags` leaves.

### After

```mermaid
flowchart LR
  RS["ReviewSlip"] --> LC["LegReport.Cut"]
  LC --> CUT["BookCut"]
  RS --> CO["Callout"]
  RS --> BS["BuildScore"]
  CUT --> TC["ticket-check partial"]
  CO --> TC
  FV["ForViewer<br/>rebuilds both"] --> TC
  LC --> FV
  CUT --> FIT["FitImpact text"]
  BS --> BOARD["highlights, optimizer, starter bases"]
  CUT --> REPLAY["replay summaries"]
  CO --> REPLAY
  REPLAY --> REC["Record Book, recap, slump nudge"]
  CUT --> EVAL["cut bands"]
```

## Verification

- **Cut:** equals `TicketHoldPct` before the floor on mixed tickets; negative and sub-dollar cuts; guessed, skipped, and
  unpriced legs; a one-leg slip; costliest-leg order with ties.
- **Callout:** each code alone; every pair, to prove the order; several `Rip Off` legs; a clean slip gives the zero
  value; a Red callout is not repeated in the tags.
- **Versus:** before reveal, the rendered page for one player holds no text, leg ID, or cut from another player's legs.
  After reveal, the cut still covers only the viewer's ticket. A viewer with no legs sees neither.
- **Ranking:** capture the ordered legs from highlights, the optimizer in all three modes, and starter bases on the
  existing test slates before the change, and assert the same output after it.
- **No letters:** a render test over the slip, tray, Build, research, Record Book, recap, guide, and market report finds
  no `Parlay A`–`Parlay F`, no `Grade A`–`Grade F`, and no "Let it ride".
- **Phone:** in the sandbox at 412 × 915, 448 × 997, and 360 wide, check a clean slip, a flagged slip, a six-leg
  same-game slip, and a Quick Picks card. Nothing scrolls sideways, the callout wraps to two lines at most, and pick
  rows stay 64px or shorter.
- **Real slips:** replay a migrated copy of the 2026-12-29 clone and compare with the pre-change run: about 2 of 31
  slips with a callout, and 2, 19, 7, and 3 slips in the four cut bands. Write the numbers in the handoff.
- **Standard:** `go generate ./...`, `golangci-lint run ./...`, `go test ./...`.

## Risks

- **A Versus pick leaks.** The callout names legs, which the letter never did. The render test above is the guard.
- **Suggestions shift.** Dropping Yellow from two rules, or a missed `Letter == ""` check, would change results without
  failing a normal test. The captured output catches it.
- **The cut reads as exact.** Same-game discounts and guessed holds make it low. "About" sits in the headline itself,
  not only in the notes.
- **The cut reads as a nudge.** "Less than $1" could sound like a green light. It has no color and no praise, and it
  always sits beside the Hit chance.
- **Callouts drift.** If `earned-price-tags` lands with other thresholds, more legs become `Rip Off`. If more than about
  a quarter of the real slips get a callout, stop and report it instead of tuning the rule here.
- **Few flagged slips in the Record Book.** Most slips will sit on the not-flagged side, about 29 of 31 today. That is
  honest, and the low-sample note still applies.
- **Overlapping edits.** `price-tag-badge-explainer` edits the same template file. Whichever lands second has to merge
  with care.

## TODO

### Phase 1: Compute the cut and the callout

Complexity: high (the per-leg cut has to match the existing ticket hold exactly, survive per-viewer filtering, and leave
a separate optimizer count unmoved)

Risk: medium (tests cover the math and ranking, but a filtering mistake would show one Versus player another's pick)

- [ ] Add `LegCut`, `BookCut`, and `Callout` to the analyzer with their copy, fill them in `ReviewSlip`, make
      `ForViewer` narrow the leg reports and rebuild both, and check each `ForViewer` caller. Cover every case in the
      cut table, the callout order, equality with `TicketHoldPct`, and viewer filtering with tests. Leave `ParlayGrade`
      in place.
- [ ] Capture suggestion output in tests first, then add `LintNote`, move `one_game_pile` and `same_game_parlay` to it
      with neutral copy, count Notes with Yellow in the optimizer, and handle the level in the web labels and styles,
      the tray notes, the catalog, and the eval severity names. Update the linter docs in
      `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter`
      entry.

### Phase 2: Show the cut and callout instead of the letter

Complexity: medium (one partial replaces another on several screens, and each has its own viewer scope and space limits)

Risk: medium (render tests catch leftover letters and leaks, but phone layout needs a person or a screenshot to judge)

- [ ] Build the `ticket-check` partial with the cut receipt and callout line, use it on the slip panel and tray with
      `ForViewer` on every Versus path, drop a Red callout from the tags, and add render tests for clean, flagged, and
      Versus slips. Add `Book's cut` and `Callout` to the glossary and update `docs/concepts/slips.md` and
      `docs/concepts/analyzer.md`.
- [ ] Use the short chip on Quick Picks, Finish my slip, starter bases, and stacks, replace the grade verdict in their
      reason text, and rewrite the research fit text around the cut, with tests for each surface.
- [ ] Rewrite the grading guide section and its catalog rows as "Book's cut and callouts" at `#ticket-cost`, keep the
      old anchor working, point the help bubbles at the new one, and check the changed screens at all three phone
      widths.

### Phase 3: Move the Record Book off letters

Complexity: medium (replay, rollups, a chart, the recap, and the losing-streak note share one input that changes shape)

Risk: medium (settled slips read differently at once, and chart placement is only partly covered by tests)

- [ ] Replace the letter and score in the replay summaries with checked, callout, and cut, change
      `ClassifyProcessResult` and its copy, and update the recap, slip and member history, and slump nudge with their
      tests. Rewrite the glossary's `Process vs. Outcome` entry and that section of the analyzer rules.
- [ ] Turn the grade table into the four cut bands and the matrix into flagged and not-flagged columns, update the units
      chart labels, cover empty and unchecked slips with tests, and update `docs/concepts/record-book.md`.

### Phase 4: Remove the letter and measure

Complexity: medium (the hidden score has to outlive the type that carried it, across board, research, and eval)

Risk: medium (the compiler finds most readers, but a wrong "was it scored?" check would quietly empty a shelf)

- [ ] Replace `ParlayGrade` with `BuildScore`, switch every `Letter == ""` check to `Scored`, and delete the letters,
      verdict tables, and old view types and partial. Confirm the captured suggestion output still matches. Remove
      `Parlay grade` from the glossary, and update the analyzer section and odds diagram in `ARCHITECTURE.md` and the
      remaining docs that name the grade.
- [ ] Change the market report, its JSON, web page, and `cmd/eval` output to the cut bands, bump `eval.SnapshotVersion`,
      add the render test that finds no letters on any page, and replay a migrated copy of the clone, writing the
      callout rate and band counts into the handoff.
