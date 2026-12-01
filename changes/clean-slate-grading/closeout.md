# Close-out

## Overview

Grading is now one pure-Go pass over odds and kickoffs. The model, nfelo, and the eval suite are gone. Each leg shows a
Hit chance percent and an A–F Value grade; each slip shows an A–F Parlay grade, a sweat-pacing line, and Red, Yellow,
and Green construction banners. The Record Book replays the same review over archived pre-kickoff odds.

```mermaid
flowchart LR
  subgraph before [Before]
    OB[odds + model + nfelo + context feeds] --> EB["EngineV2 / EngineV1"]
    EB --> BD["one leg badge: letter ± suffix, descriptor, role, signal pills, model lean"]
    EB --> SB["slip letter + Reach + On pace"]
    EB --> WB["18 mixed warnings"]
    EB --> VB["eval: metrics, gates, exports, Grading Results"]
  end
  subgraph after [After]
    OA[multi-book odds + kickoffs] --> MA["odds math: implied, de-vig, hold, median book"]
    MA --> HA["Hit chance pill (tinted percent)"]
    MA --> VA["Value grade pill (A–F)"]
    HA --> RA["LegReport"]
    VA --> RA
    LA["construction linter: Red / Yellow / Green"] --> PA["Parlay grade (A–F)"]
    VA --> PA
    RA --> SA["ReviewSlip: pills, receipts, pacing line, banners"]
    PA --> SA
    PA --> RP["replay: Record Book + Process vs. Outcome"]
  end
```

## Consequences

- **Easier:** one letter per leg means the board, explorer, research page, slip, tray, highlights, and Record Book can
  never disagree about a leg. There is no reach cap or fit cap left to reconcile.
- **Easier:** math and copy have one home. A scoring row or lint finding carries its own sentence, so `review.go` maps
  fields and a missing word is a compile error rather than a copy drift.
- **Easier:** a new scoring or lint code is documented and tested by adding one `Catalog()` entry, because the
  `/docs/grading` handler test walks the same slice the engine scores from.
- **Easier:** deploys are Go-only. No Python training pipeline, no embedded model artifact, no gate files, no benchmark
  CI step, and no `cmd/eval` to keep aligned with the engine.
- **Easier:** a Record Book cache miss loads only the games, pre-kickoff odds, and roster positions `ReviewSlip` reads.
- **Harder:** every settled slip re-grades under the new rules, so past Process vs. Outcome stamps change and old Build
  grade comparisons are meaningless. That is intended, and the release note should say it.
- **Harder:** a Value letter now depends on measured market depth. A stale or one-off book price can move a letter, and
  a one-book line still earns a letter with an info-only row.
- **Harder:** any new analyzer leg must pass through `FillPositions` before `Lint`, or the position-based rules quietly
  stop firing. Nothing fails loudly when a position is missing.
- **Harder:** the outside-number seam is gone. If a future feature wants a projection, nfelo, or a model lean, it is a
  new source and a new design, not a field to re-enable.
- **Revisit:** whether the human implied percentage should keep sitting beside the Hit chance pill, whether thin markets
  belong in "cleanest builds", and whether highlights combos should pay for pacing they never render.

## Alternatives considered

- **Patch the old engine instead of rebuilding.** Dropping Reach and relabeling roles would keep the leg-fit coupling and
  the model, so the same three confusions would grow back. Rewriting in place also meant every caller kept importing
  `analyzer`, so imports never churned.
- **Build the new engine in a new package.** A cleaner import graph, rejected because board and research already share
  `analyzer`'s loaders and the old files could go one at a time instead.
- **Keep a `GradingEngine` interface for future versions.** Nothing needs two engines once evals are gone; the interface
  was the only reason `EngineV1` was still compiled.
- **Keep one combined letter per leg.** It cannot separate "is this likely" from "is this good value", which was the
  core complaint, and it forced the hardest invariant in the old code.
- **Freeze grades at lock time in SQLite.** It would save the replay, but the backfill needs the replay anyway, and the
  cache already absorbs repeats per group.
- **Model same-game payouts.** That needs the copula this change removes. Bloat and vig stack read the legs' own prices,
  and a Green finding plus one sentence carries the haircut instead.
- **Add a second return value to `BuildSharpLineBenchmarks` for `MarketQuote`.** Rejected for a sibling
  `BuildMarketQuotes`, which keeps every existing sharp-benchmark caller and test untouched.

## Implementation notes

- The design's arithmetic was wrong in two places and the code follows the corrected math. Stacked worst-case factors
  bottom out at 16, not 26, so no clamp row exists. Seven `+280` legs take a 12-point bloat charge; the −15 cap starts
  at eight legs.
- The `−6.5` favorite threshold is `line <= -6.5`, so exactly `−6.5` fires, and the key-number verdict names the key it
  actually sits on rather than always saying 3.
- `vig_stack` rounds a hold just over 25% up to the first charged point, so 26.5% fires instead of truncating to zero.
- Positions are copied onto analyzer legs at the construction point rather than by the loaders, because
  `LoadSlipSignals` and `LoadBoardSignals` return games and stats. Any new construction path has to do the same.
- The highlights combo pool is A Value legs only, so the old B-grade stack-partner path went away. A bare spread with no
  two-way quote now grades A on an info row, which puts thin game lines in the clean strip.
- Removing nfelo cascaded past the ingest, refresh, and store layers into the analyzer, replay, and research readers,
  because their fields could not render once the store methods were gone.
- Delivering the app still costs a full replay on a Record Book cache miss: opening one slip replays its whole group and
  season to read a letter.
- A construction chip for a friend's leg in the tray points at a leg id that only exists for your own legs, so it
  renders but does not scroll.
- Pacing copy is generic past the design's examples: one outside leg "waits for Thursday night" or "the weekend", and
  two outside legs on different days "wait for other days". A leg with no game or a zero kickoff is skipped in pacing
  but still grades, and a one-leg slip shows a 100% payout share because that leg is the ticket.

## Follow-ups

- Remove the human implied percentage from the research bet row, the board row, and the slip summary now that the Hit
  chance pill carries the same number, or state in the docs why both stay.
- Run the 375 px sandbox pass over the slip, tray, board, research page, and Record Book in light and dark themes:
  open every receipt, tap each banner chip, and confirm the four chance tints stay distinct.
- Trim the ignored `PlayerStats` parameter from `board.Explore` and update its callers and tests so the signature stops
  advertising a stats map it no longer reads.
- Give highlights combos a parlay-only path that skips pacing, keeping `TestSelectHighlightsFitLatencyBudget` green as
  the pool grows.
- Point a tray construction chip at a friend's leg, or drop the chip when that row is not on screen, so every named leg
  scrolls somewhere.
- Decide whether a one-book price should be eligible for "cleanest builds", or add a market-depth row so an A on a thin
  line is visible in the receipt.
- Clear the 76 `good-vibes docs lint` warnings that predate this change (missing ADR closed dates and the front matter
  in `history-file.md` and three runbooks), and list `0025_drop_nfelo.sql` in the schema doc's migration list.
