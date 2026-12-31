# Design: Replace the Parlay grade with the book's cut and one callout

## Key decisions

**Approach:** Each `LegReport` carries its own cut. The ticket's cut is the product of its legs' cuts, and a separate
rule picks at most one callout. The old grade shrinks to a hidden build score that only ranks suggestions.

- The cut is the number behind today's vig stack. Its math does not change; it only stops being hidden.
- The callout order is fixed: first Red finding, then the worst `Rip Off` leg, then bloat. Nothing else fires one.
- `one_game_pile` and `same_game_parlay` move from Yellow to a new quieter level, Note.
- Process vs. Outcome reads "did a callout fire?" instead of a letter.
- Findings render as **leg links**: one row per finding with leg pictures, a symbol, and a short label. The analyzer
  owns the label and one short sentence; the row shows the sentence only when opened.
- `Fair Price` loses its badge on every leg. The tag itself, its slug, and its rows do not change, because ranking,
  filters, replay, and reports read them.

**Ruled out:**

- A new letter curve, or a letter for the cut. Neither can be explained in one sentence.
- Coloring the cut. It mostly follows leg count, so a red cut would scold people for long parlays.
- Making the typed sportsbook price part of the cut. `record-real-wager-odds` settles that price first.
- Trimming today's paragraphs in place, or repeating a finding under each leg. Names and lines are already on the rows.
- Drawing connector lines between leg rows. Linked legs are often far apart, and a teammate's leg is not in the tray
  list.
- Returning an empty tag for a fair leg. An empty tag already means "not graded", and board pools skip it.
- Deleting the numeric score. Highlights, the optimizer, and starter bases sort by it.

**Touches:** `internal/analyzer`, `internal/web` with its templates, `internal/board`, `internal/research`,
`internal/replay`, `internal/record`, `internal/eval`, `cmd/eval`, the grading guide, the docs, and the glossary.

**Must not change:** Hit chance, Price tags, expected value, pacing, when any construction rule fires, the numeric
result of `ScoreParlay` and `TicketHoldPct`, and which legs Quick Picks, Finish my slip, and starter bases return.

**Done when:** no page prints a Parlay letter or score; no leg wears a `Fair Price` badge; every ticket with a priced
leg shows its cut; a slip with no problem shows no verdict; a Versus player never sees another player's leg through the
cut, callout, or leg links; no finding shows a full sentence until tapped or appears twice on one screen; suggestion
output is the same before and after; and the replayed clone reports cut bands and a callout rate near 2 in 31 slips.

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
- `earned-price-tags` has landed, so `Rip Off` always means a measured problem, including heavy chalk.
- In the tray, `traySlipNotes` prints Yellow findings as paragraphs and `trayLintBadgesForLeg` repeats each Red or Green
  one under every leg it names, with a `Rip Off` verdict there too. The slip panel shows the same findings as
  `slip-review-tags`. Both take `LintFinding.Title` and `Detail`, and `Detail` spells out every leg through `describe`.
- `LegVisual` already draws a player's portrait or a team logo, with initials when there is no photo.
- The tray lists only the viewer's legs, but a Co-Op finding can name a teammate's leg. A `leg-visual` inside a row's
  `<summary>` must stay plain spans.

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
    Code, Short, Title, Detail string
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

The codes are `callout_conflict`, `callout_rip_off`, and `callout_bloat`. `Short` is the red finding's own label,
"Overpriced leg", or "Long build, thin pay". The title names the leg or problem, and the detail gives the reason and one
thing to change. A `Rip Off` callout reuses the leg's own verdict. A Red finding shown as the callout is dropped from
the construction tags on that surface, so nobody reads it twice. Other Red findings keep their tags.

### Note severity

`LintNote LintSeverity = -1` sorts after Green and leaves Green as the zero value. `one_game_pile` and
`same_game_parlay` use it, keep their codes, triggers, and anchors, and lose the scolding copy: `same_game_parlay` no
longer tells people to split across games. Notes render in neutral colors.

The optimizer has its own count of Yellow findings. It counts Note findings the same way, in both the pair tables and
the final scoring, so its ranking does not move.

### Leg links

`LintFinding` gains `Kind` and `Short`, and `Detail` is rewritten to one sentence with no player names or lines.

```go
type LintKind string // "together", "apart", "crowded", "book", "report"

type LintFinding struct {
    // existing fields, plus:
    Kind  LintKind
    Short string // at most 24 characters, such as "Rise together"
}
```

| Code | Kind | Short |
| ---- | ---- | ----- |
| `pass_catch_stack` | together | Rise together |
| `quiet_game_stack` | together | Both want a quiet day |
| `shootout_stack` | together | All need a shootout |
| `clock_drain_stack` | together | Same game script |
| `fav_rb_td` | together | A lead helps the TD |
| `dog_passing_stack` | together | Chasing helps both |
| `trailing_rb` | apart | Trailing cuts runs |
| `total_contradiction` | apart | Under fights the overs |
| `total_over_contradiction` | apart | Over fights the unders |
| `fav_spread_under` | apart | Blowout vs. quiet game |
| `blowout_passing` | apart | Blowout cuts passing |
| `dog_spread_fav_ml` | apart | Needs a narrow win |
| `dog_spread_fav_ml_middle` | apart | Room in the middle |
| `pass_vs_rush` | apart | Share the ball |
| `td_cluster` | crowded | Same end zone |
| `receiver_cluster` | crowded | Share the targets |
| `book_refuses` | book | Books won't take it |
| `book_may_refuse` | book | Books may block it |
| `injured_player` | report | The listed status, such as "Questionable" |
| `weather_over` | report | Weather risk |
| `one_game_pile`, `same_game_parlay` | crowded | "3 in one game" |

Use the catalog's exact code strings where this table differs. Severity still sets the color, and `Kind` sets the
symbol, so color is never the only signal.

What each finding becomes on a slip:

```mermaid
flowchart TD
  F["Findings for this viewer"] --> C{"Is it the callout?"}
  C -->|"yes"| CO["Callout row, on top"]
  C -->|"no"| N{"Note severity?"}
  N -->|"yes"| CH["Small chip beside the cut:<br/>3 in one game"]
  N -->|"no"| RO["Leg link row:<br/>pictures, symbol, label"]
  RO --> M["Up to three rows,<br/>then a + more control"]
  RO -.->|"opened"| D["One sentence, the legs by name<br/>and owner, and the guide link"]
  RO --> G["Matching symbol<br/>on each named leg row"]
```

- **Row.** One `leg-link` partial, built on `<details>` so it works without script. Closed, it is a single line at least
  44px tall: up to three overlapping small pictures (then `+N`), the symbol, and `Short`. Rows sort Red, Yellow, Green.
- **Callout.** The same partial in a stronger style, so there is one thing to learn. It counts toward the three rows.
- **Leg rows.** Each named leg gets one symbol after its name, for its loudest finding, with screen-reader text. It is a
  plain span and leaves the row at 64px or less. The paragraphs under legs go away, including the `Rip Off` verdict: the
  pill already says `Rip Off`, and the reason is in the leg's receipt.
- **Same-game line.** "Straight math" and the "Books know these move together" sentence leave the findings. The cut
  receipt's same-game note carries that point once.
- **Small pictures.** `leg-visual` gets a compact size with no jersey number.
- **Slip panel.** It uses the same rows in place of its finding tags, so the tray and panel match.

For the slip that prompted this (Rattler over, Olave over, Etienne over), five paragraphs become a "3 in one game" chip
and two rows: Rattler and Olave "Rise together", and Rattler and Etienne "Share the ball".

### Fair Price without a badge

`ValuePillView` gains `Badge bool`, set in the one place that builds it and true only for `Good Price` and `Rip Off`.
`Has` keeps its meaning, so receipts and other readers still know the leg was graded.

| Surface | Fair leg |
| ------- | -------- |
| `leg-value-pill`, so the slip, tray detail, research, and Live | No pill |
| Tray's closed leg row | No pill |
| Record Book member leg history | No pill |
| Research price label | Blank instead of `Fair Price`; `+EV` and `Low Vig` stay |
| Pick cells and market buttons | No change; a fair cell is already plain |
| Highlights and Quick Picks help text | "Picks with no price problem" instead of naming both tags |
| Film Room God and Glue Eater rules | "picks that weren't a Rip Off"; the rule itself is unchanged |
| Grouped board view, tag filters, Record Book and market report tables, guide, glossary | Keep the name |

A fair leg's verdict and rows move into its Hit chance receipt under a plain "Price" heading, with the guide link, so
"no market read yet" and the guessed-hold note stay one tap away. Live has no Hit chance receipt, so a fair leg shows
nothing there. An ungraded leg must not look checked: its receipt has no "Price" part at all.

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
- **Slip panel and tray.** The chip takes the letter's place in the `slip-review-tags` strip. The callout's short label
  sits on its own line, visible without a tap.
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
- **Leg links:** every catalog code has a `Kind` and a `Short` of 24 characters or fewer; every `Detail` is one sentence
  of at most 100 characters and names no player; a finding code and leg set renders once per page; the fourth row sits
  behind the "more" control; missing photos fall back to initials; a teammate's leg shows its owner when opened.
- **The slip in the screenshot:** rebuild it as a test fixture and check it renders one chip, two closed rows, and
  matching symbols on the leg rows, with no visible sentence.
- **Fair Price:** a render test over the slip, tray, research, Live, featured cards, and member history finds no
  `Fair Price` badge on a fair leg, and still finds `Good Price` and `Rip Off`. A fair leg's Hit chance receipt holds
  its verdict and rows. The grouped board view, filters, and tables still name the tag.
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
- **Labels get too clever.** Four words can confuse more than a paragraph. Show the rows to two members and ask what
  each one means before closing the change.
- **"Rise together" reads as a tip.** Linked legs are not a better bet. The opened sentence stays neutral, and the cut
  receipt says books pay less for them.
- **The cut reads as exact.** Same-game discounts and guessed holds make it low. "About" sits in the headline itself,
  not only in the notes.
- **The cut reads as a nudge.** "Less than $1" could sound like a green light. It has no color and no praise, and it
  always sits beside the Hit chance.
- **Callouts drift.** If `earned-price-tags` lands with other thresholds, more legs become `Rip Off`. If more than about
  a quarter of the real slips get a callout, stop and report it instead of tuning the rule here.
- **Few flagged slips in the Record Book.** Most slips will sit on the not-flagged side, about 29 of 31 today. That is
  honest, and the low-sample note still applies.
- **A missing badge reads as "good".** It means nothing stood out, not that we checked and liked it. The receipt says
  which.
- **Overlapping edits.** `price-tag-badge-explainer` adds links inside `leg-value-pill` and says every tag badge stays
  visible. If it lands first, its fair-tag links move with the receipt. If this lands first, its `Fair Price` explainer
  is needed only on the Record Book and market report tables, and its proposal needs that edit.

## TODO

### Phase 1: Compute the cut and the callout

Complexity: high (the per-leg cut has to match the existing ticket hold exactly, survive per-viewer filtering, and leave
a separate optimizer count unmoved)

Risk: medium (tests cover the math and ranking, but a filtering mistake would show one Versus player another's pick)

- [x] Add `LegCut`, `BookCut`, and `Callout` to the analyzer with their copy, fill them in `ReviewSlip`, make
      `ForViewer` narrow the leg reports and rebuild both, and check each `ForViewer` caller. Cover every case in the
      cut table, the callout order, equality with `TicketHoldPct`, and viewer filtering with tests. Leave `ParlayGrade`
      in place.
- [x] Capture suggestion output in tests first, then add `LintNote`, move `one_game_pile` and `same_game_parlay` to it
      with neutral copy, count Notes with Yellow in the optimizer, and handle the level in the web labels and styles,
      the tray notes, the catalog, and the eval severity names. Update the linter docs in
      `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter`
      entry.

### Phase 2: Show the cut and callout instead of the letter

Complexity: medium (one partial replaces another on several screens, and each has its own viewer scope and space limits)

Risk: medium (render tests catch leftover letters and leaks, but phone layout needs a person or a screenshot to judge)

- [x] Build the `ticket-check` partial with the cut receipt and callout line, use it on the slip panel and tray with
      `ForViewer` on every Versus path, drop a Red callout from the tags, and add render tests for clean, flagged, and
      Versus slips. Add `Book's cut` and `Callout` to the glossary and update `docs/concepts/slips.md` and
      `docs/concepts/analyzer.md`.
- [x] Use the short chip on Quick Picks, Finish my slip, starter bases, and stacks, replace the grade verdict in their
      reason text, and rewrite the research fit text around the cut, with tests for each surface.
- [x] Rewrite the grading guide section and its catalog rows as "Book's cut and callouts" at `#ticket-cost`, keep the
      old anchor working, point the help bubbles at the new one, and check the changed screens at all three phone
      widths.

### Phase 3: Turn findings into picture rows

Complexity: medium (analyzer copy, viewer scope, and two screens that show findings differently today have to meet in
one partial)

Risk: medium (tests catch repeats, long copy, and leaks, but whether a row reads clearly on a phone needs a person)

- [x] Add `Kind` and `Short` to every finding, rewrite each `Detail` as one short sentence with no names, drop the
      same-game sentence from Green findings, and show the new labels in the catalog and guide. Keep
      `CheckComboConflict` and its pick board message as they are. Test the length and no-name rules over every code,
      and update the linter tables in `docs/reference/analyzer-rules.md`.
- [x] Build the `leg-link` partial and the compact `leg-visual`, use them on the tray and slip panel for the callout and
      findings, add the Note chips and the symbol on each named leg row, and remove the paragraph notes, the per-leg
      repeats, and the straight-math line with their styles. Add the screenshot slip as a fixture, cover repeats, the
      three-row limit, and Versus with render tests, check all three phone widths, and update `docs/concepts/slips.md`
      and `docs/concepts/phone-ui.md`.

### Phase 4: Drop the Fair Price badge

Complexity: low (one flag on the shared view decides it, and the few places that print the tag directly are listed)

Risk: medium (render tests cover the badges, but moving the receipt could strand the price reason on a screen they miss)

- [x] Add `Badge` to the shared price view, hide the fair pill on every leg surface in the design's table, move a fair
      leg's verdict and rows into its Hit chance receipt, blank the fair research label, and reword the highlights help
      text and the two Record Book rules. Cover each surface and the ungraded case with render tests, and update the
      `Price tag` glossary entry, `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and
      `docs/concepts/record-book.md`.

### Phase 5: Move the Record Book off letters

Complexity: medium (replay, rollups, a chart, the recap, and the losing-streak note share one input that changes shape)

Risk: medium (settled slips read differently at once, and chart placement is only partly covered by tests)

- [x] Replace the letter and score in the replay summaries with checked, callout, and cut, change
      `ClassifyProcessResult` and its copy, and update the recap, slip and member history, and slump nudge with their
      tests. Rewrite the glossary's `Process vs. Outcome` entry and that section of the analyzer rules.
- [x] Turn the grade table into the four cut bands and the matrix into flagged and not-flagged columns, update the units
      chart labels, cover empty and unchecked slips with tests, and update `docs/concepts/record-book.md`.

### Phase 6: Remove the letter and measure

Complexity: medium (the hidden score has to outlive the type that carried it, across board, research, and eval)

Risk: medium (the compiler finds most readers, but a wrong "was it scored?" check would quietly empty a shelf)

- [x] Replace `ParlayGrade` with `BuildScore`, switch every `Letter == ""` check to `Scored`, and delete the letters,
      verdict tables, and old view types and partial. Confirm the captured suggestion output still matches. Remove
      `Parlay grade` from the glossary, and update the analyzer section and odds diagram in `ARCHITECTURE.md` and the
      remaining docs that name the grade.
- [x] Change the market report, its JSON, web page, and `cmd/eval` output to the cut bands, bump `eval.SnapshotVersion`,
      add the render test that finds no letters on any page, and replay a migrated copy of the clone, writing the
      callout rate and band counts into the handoff.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 5 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 6 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
