---
slug: ticket-cost-callouts
run: 20261231-172359-ticket-cost-callouts
outcome: done
generated: 2026-12-31T19:40:38Z
---

# Run summary: ticket-cost-callouts

## Outcome

- Status: done
- Branch: ticket-cost-callouts
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 12 of 12
- Phases: 6
- Checkpoints: 2
- Duration: 7m59s
- Cost: $0.22
- Fresh input tokens: 615799
- Cache read tokens: 9040836
- Cache write tokens: 0
- Output tokens: 93748

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 9409800 | $0.17 |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 340583 | $0.06 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 10m9s | 88% |
| Worker commands | 1m23s | 12% |
| Gate checks | 2s | 0% |
| Overlap | 3m35s | 31% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test` | other | 7 | 1m31s |
| `go test -short ./...` | test | 6 | 1m19s |
| `good-vibes verify lint` | other | 5 | 1m6s |
| `golangci-lint run ./...` | lint | 2 | 59s |
| `python3 - <<'PY' from pathlib import Path p = Path('internal/analyzer/parlay.go') s = p.read_text() s = s.replace(''' HighHoldThreshold = 0.08 parlayHighHoldPct = HighHoldThreshold parlayStandardLegDec = 2.0''', ''' HighHoldThreshold = 0.08 parlayStandardLegDec = 2.0''') s = s.replace(''' hold, _, ok := ticketHoldStats(legs, reports, games) if !ok { hold = 0 }''', ''' hold, ok := ticketHoldStats(legs, reports, games) if !ok { hold = 0 }''') s = s.replace('''func TicketHoldPct(legs []Leg, reports []LegReport, games map[string]Game) float64 { hold, _, ok := ticketHoldStats(legs, reports, games) if !ok { return 0 } return hold }''', '''func TicketHoldPct(legs []Leg, reports []LegReport, games map[string]Game) float64 { hold, ok := ticketHoldStats(legs, reports, games) if !ok { return 0 } return hold }''') s = s.replace('''func ticketHoldStats(legs []Leg, reports []LegReport, games map[string]Game) (hold float64, highHold int, ok bool) { product := 1.0 counted := 0 for i, leg := range legs { decimal := parlay.AmericanToDecimal(leg.Odds) if decimal <= 1` | other | 1 | 24s |

Duplicate work:

- `go test -short ./...`: 6 runs, 1m19s; the gate ran `test` 16 times, 2m36s.
## Phases

### Phase 1: Compute the cut and the callout

Tasks:

- [x] Add `LegCut`, `BookCut`, and `Callout` to the analyzer with their copy, fill them in `ReviewSlip`, make `ForViewer` narrow the leg reports and rebuild both, and check each `ForViewer` caller. Cover every case in the cut table, the callout order, equality with `TicketHoldPct`, and viewer filtering with tests. Leave `ParlayGrade` in place.
- [x] Capture suggestion output in tests first, then add `LintNote`, move `one_game_pile` and `same_game_parlay` to it with neutral copy, count Notes with Yellow in the optimizer, and handle the level in the web labels and styles, the tray notes, the catalog, and the eval severity names. Update the linter docs in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter` entry.

Phase totals: 1 checkpoints, 6m14s, $0.09, 4269824 input / 49231 output / 3967612 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `LegCut`, `BookCut`, and `Callout` to the analyzer with their copy, fill them in…

- Added `LegCut`, `BookCut` (with `LegCost`), and `Callout` to the analyzer, including cut headlines, short chips, notes, and callout copy for conflict, Rip Off, and bloat.
- `ReviewSlip` now fills every `LegReport.Cut` from the same hold/fair-chance path as `TicketHoldPct`, totals the ticket cut, and picks at most one callout in the fixed Red -> Rip Off -> bloat order.
- `ForViewer` now narrows `Review.Legs` with the viewer's legs and rebuilds `Cut` and `Callout` from the remaining reports and lints; a viewer with no legs still gets the zero slip.
- Covered every cut-table case (measured, guessed singular/plural, skipped singular/plural, unpriced, same-game, sub-dollar, negative, no known leg, costliest ordering/ties/cap), `TicketHoldPct` equality, callout order and pairs, and viewer filtering in `cut_callout_test.go`.
- Checked every `ForViewer` caller: all three call sites in `internal/web/pick.go` use the result only through `ChanceBreakdown`, which remains compatible with narrowed reports.

### Task 2: Capture suggestion output in tests first, then add `LintNote`, move `one_game_pile` and…

- Added `LintNote` (`-1`) below Green and moved `one_game_pile` and `same_game_parlay` to it with neutral, advice-free copy; catalog rows now carry `Note`.
- Handled `Note` in web labels, neutral styles, tray notes, the grading catalog, and eval severity names; the tray renders Note findings as quiet slip-wide notes.
- Counted Note findings with Yellow in the optimizer's single-leg, pair-table, and final scoring paths so rankings do not move.
- Added `suggestions_snapshot_test.go` pinning ordered suggestion legs from highlights, fit highlights, the optimizer in all three modes, and starter bases, plus targeted optimizer Note-count and render tests.
- Updated the linter docs in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter` entry.

### Phase review fix

- `legCut` now counts a leg whose market has no baseline hold when its report carries a no-vig fair reference, marks it known and not guessed, and keeps `BookCut.Share` equal to `TicketHoldPct`; added a test with an `OTHER` leg carrying a sharp quote.
- `ForViewer` pairs legs with reports by `LegReport.LegID` via `matchLegReport` and returns the zero slip when the report slice length does not match, with tests for reordered reports and mismatched slices.
- `lintSeverity` derives its class from `analyzerSeverityClass(key)`, removing the duplicate severity-to-class table.
- Removed the unused `.ui-leg-note[data-lint-severity="note"]` CSS rule.
- Updated the `Lint` and `finish` comments to name Note as the last severity level, and corrected the `LegCut.Known` and `ForViewer` comments to match their contracts.

### Phase 2: Show the cut and callout instead of the letter

Tasks:

- [x] Build the `ticket-check` partial with the cut receipt and callout line, use it on the slip panel and tray with `ForViewer` on every Versus path, drop a Red callout from the tags, and add render tests for clean, flagged, and Versus slips. Add `Book's cut` and `Callout` to the glossary and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.
- [x] Use the short chip on Quick Picks, Finish my slip, starter bases, and stacks, replace the grade verdict in their reason text, and rewrite the research fit text around the cut, with tests for each surface.
- [x] Rewrite the grading guide section and its catalog rows as "Book's cut and callouts" at `#ticket-cost`, keep the old anchor working, point the help bubbles at the new one, and check the changed screens at all three phone widths.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Build the `ticket-check` partial with the cut receipt and callout line, use it on the…

- Added the `ticket-check` partial: a neutral Book's cut chip with a receipt (screen-reader-labeled 100-wide bar, headline, costliest legs, single `-110` comparison, notes), plus a stronger callout line whose short label is visible without a tap and whose full sentence stays in the opened detail.
- Mapped `BookCut` and `Callout` into `SlipReviewView` (`BookCutView`, `LegCostView`, `CalloutView`) and replaced the slip panel, tray, and shared slip strip's Parlay grade with `ticket-check`; the panel/tray/share conditions now use `SlipReviewView.HasAnything`.
- Scoped Versus tickets on every slip panel and tray path through `ReviewedSlip.ForTicket` (built on `ForViewer`), before and after reveal; a viewer with no legs gets no cut or callout, while Co-Op keeps the whole shared ticket.
- Dropped the first Red finding from construction tags (and tray leg notes) when it becomes the conflict callout, leaving other findings alone.
- Added clean, flagged, and Versus render tests in `internal/web/ticket_check_test.go`, updated existing panel/tray/share expectations, added `Book's cut` and `Callout` glossary entries, and updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

### Task 4: Use the short chip on Quick Picks, Finish my slip, starter bases, and stacks, replace…

- Added `Cut` (`analyzer.BookCut`) to `board.StarterBase`, `board.ParlayHighlight`, and the web suggestion views, populated from `ReviewSlip.Cut`; suggestion `Reason` text now uses `Cut.Headline` instead of the grade verdict.
- Replaced the `parlay-grade` partial on Quick Picks, Finish my slip, starter bases, the game stack card, and hub highlight parlays with a new `book-cut-short` partial that renders only the neutral short chip (`Cut ~$17` / `Cut <$1`) with no receipt or callout.
- Rewrote the research fit text around the book's cut: `Book's cut goes from about $14 to about $17 of every $100`, with a start variant for an empty slip, `less than $1` for sub-dollar cuts, no positive tone from the cut change, and no line when the dollar cut is unchanged.
- Added tests for each surface and the fit text, including render checks that the five suggestion surfaces show the short chip and no `data-parlay-grade` or receipt, and updated the Quick Pick/analyzer/slips glossary and concept doc wording.

### Task 5: Rewrite the grading guide section and its catalog rows as "Book's cut and callouts" at…

- Rewrote the guide's Parlay grade section and catalog rows as "Book's cut and callouts" at `#ticket-cost`, with cut mechanics and the three callout codes (`callout_conflict`, `callout_rip_off`, `callout_bloat`) documented.
- Kept the old `#parlay-grade` anchor as an empty target beside the new section and changed the guide nav, copy, and help bubbles (cut, callout, and the legacy partial) to `/docs/grading#ticket-cost`.
- Updated the guide/catalog render, anchor, and help-bubble tests, plus the docs that list guide anchors and bubble targets.
- Added `/docs/grading` to the phone audit and ran it: 90 checks passed across 15 routes, 3 viewports (360, 412, 448), and both default themes.

### Phase review fix

- Exported `analyzer.CutDollars` as the one formatter for the cut's whole-dollar text and sub-dollar floor, used it in `buildBookCut`, and removed `fitCutDollars` from `internal/research`.
- Rewrote the two stale sentences in `docs/reference/analyzer-rules.md` so the slip panel strip and ticket read name the book's cut, callout, pacing, and findings.
- Updated the tray comment in `internal/web/pick.go` to say the callout's Red finding is left out of the notes and the strip keeps the cut chip, callout, and pacing.
- Renamed `lintViewsWithoutCallout` to `findingsWithoutCallout` and deleted the unused `BookCutView.Share` field and assignment.
- Assigned `BookCut.Headline` once before the short-label branch in `buildBookCut`, so the headline rule no longer appears twice.

### Phase 3: Turn findings into picture rows

Tasks:

- [x] Add `Kind` and `Short` to every finding, rewrite each `Detail` as one short sentence with no names, drop the same-game sentence from Green findings, and show the new labels in the catalog and guide. Keep `CheckComboConflict` and its pick board message as they are. Test the length and no-name rules over every code, and update the linter tables in `docs/reference/analyzer-rules.md`.
- [x] Build the `leg-link` partial and the compact `leg-visual`, use them on the tray and slip panel for the callout and findings, add the Note chips and the symbol on each named leg row, and remove the paragraph notes, the per-leg repeats, and the straight-math line with their styles. Add the screenshot slip as a fixture, cover repeats, the three-row limit, and Versus with render tests, check all three phone widths, and update `docs/concepts/slips.md` and `docs/concepts/phone-ui.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `Kind` and `Short` to every finding, rewrite each `Detail` as one short sentence…

- Every `LintFinding` now carries `Kind` (`together`, `apart`, `crowded`, `book`, `report`) and a `Short` label under 24 characters; every `Detail` is one sentence of at most 100 characters with no player, owner, team, or line.
- Removed the same-game sentence from Green findings; the cut receipt's same-game note now carries that point alone.
- `CatalogEntry` exposes `LintKind` and `Short`, and the grading guide renders the short label with a `data-lint-kind` marker. Conflict callouts use the finding's `Short` label.
- Added a kitchen-sink copy test that trips all 22 codes and checks short length, one-sentence shape, length limit, and no-name/no-line rules, alongside catalog coverage checks.
- Updated the linter tables and copy notes in `docs/reference/analyzer-rules.md` and the matching analyzer concept text. `CheckComboConflict` and its pick board messages are unchanged.

### Task 7: Build the `leg-link` partial and the compact `leg-visual`, use them on the tray and…

- Added the `leg-link` partial and compact `leg-visual` size: closed rows show up to three overlapping 20px pictures without jersey numbers (or initials when no photo), a kind symbol, and the short label; opened rows show the sentence, named legs with owners, and the guide link.
- Wired findings and callouts through `leg-link` on the slip panel and tray, moved Note findings to neutral chips beside the cut, added one matching kind symbol after each named leg row, capped visible rows at three counting the callout, and hid extras behind `+N more`.
- Removed the tray's paragraph notes, per-leg finding and Rip Off repeats, and the straight-math line, along with their CSS; the cut receipt's same-game note is now the one place for that point.
- Added the screenshot slip fixture and render tests for one chip plus two rows, matching leg symbols, repeated-row dedupe, the three-row limit, compact initials fallback, teammate owners, and Versus privacy; updated docs and the phone audit now also checks the pick tray at 360/412/448 (96 checks passed across 16 routes).
- Added `Kind` to the analyzer callout so callout rows wear the same symbol family as findings; the grading guide's short-label chips now carry the symbol too.

### Phase review fix

- Restored the screen-reader severity label in the `leg-link` summary and the opened severity header, and set `SeverityLabel` on the callout view (`Red` for `CalloutConflict`, `Yellow` otherwise).
- Removed `calloutKindFallback`; `calloutView` now reads `callout.Kind` directly from the analyzer.
- Dropped the dead `seenLink` second-pass de-duplication in `finalizeTicketCheck`.
- Matched `docs/reference/analyzer-rules.md` to the catalog's `Injury status` label and noted that the live finding's `Short` is the player's listed status.
- Stabilized `TestSingleflightFailureLogsOnce/runFlightEnrich` by waiting for every caller goroutine to start before releasing the held flight, so the test no longer fails when callers are scheduled late.

### Phase 4: Drop the Fair Price badge

Tasks:

- [x] Add `Badge` to the shared price view, hide the fair pill on every leg surface in the design's table, move a fair leg's verdict and rows into its Hit chance receipt, blank the fair research label, and reword the highlights help text and the two Record Book rules. Cover each surface and the ungraded case with render tests, and update the `Price tag` glossary entry, `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/concepts/record-book.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Add `Badge` to the shared price view, hide the fair pill on every leg surface in the…

- Added `ValuePillView.Badge`, true only for `Good Price` and `Rip Off`, and hid the fair pill from `leg-value-pill`, `leg-live-review-pills`, the tray's closed leg row, and Record Book member leg history while leaving pick cells, market buttons, grouped views, filters, tables, guide, and glossary on the tag.
- Moved a `Fair Price` leg's verdict and rows into its Hit chance receipt under a plain "Price" heading with the guide link, left ungraded receipts with no Price part, and blanked the fair research `PriceLabel`.
- Reworded the highlights/Quick Picks help text to "no price problem" and the Film Room God and Glue Eater rules and explanations to "picks that weren't a Rip Off".
- Covered fair, `Good Price`, `Rip Off`, and ungraded cases with tests across the shared pill, slip and tray, research, Live, featured cards, and member history, plus research price labels and tag rules.
- Updated `GLOSSARY.md` (`Price tag`), `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/concepts/record-book.md`; the in-app FAQ answer now matches the badge behavior.

### Phase review fix

- Anchored the fair-leg receipt test to the actual Price heading markup, so deleting the heading fails the suite.
- Reworded both `docs/concepts/slips.md` descriptions of leg pills: a Price pill shows only for `Good Price` or `Rip Off`, and a `Fair Price` leg's verdict and rows sit in its chance receipt.
- Updated `LegReviewView` and `ValuePillView` comments and documented what `Has` (the leg was graded) and `Badge` (the tag renders its own pill) mean.

### Phase 5: Move the Record Book off letters

Tasks:

- [x] Replace the letter and score in the replay summaries with checked, callout, and cut, change `ClassifyProcessResult` and its copy, and update the recap, slip and member history, and slump nudge with their tests. Rewrite the glossary's `Process vs. Outcome` entry and that section of the analyzer rules.
- [x] Turn the grade table into the four cut bands and the matrix into flagged and not-flagged columns, update the units chart labels, cover empty and unchecked slips with tests, and update `docs/concepts/record-book.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Replace the letter and score in the replay summaries with checked, callout, and cut…

- Replaced `SlipReviewSummary`'s letter and score with `Checked`, `CalloutCode`, and `CutShare`, and populated the summary for every replayed slip so unchecked slips stay unclassified.
- Changed `ClassifyProcessResult(checked, flagged, result)` (and `ClassifyProcessOutcome`) to read whether a callout fired, with the new Clean Hit, Tough Beat, Total Bailout, and Book Donation copy, covered by analyzer tests for all four cases, unchecked slips, and pushes/pending.
- Updated recap, Record Book slip history, and member leg history to show a neutral `Cut ~$N` / `Cut <$1` chip in place of the `Parlay A–F` pill, with Process vs. Outcome stamps driven by the replay check and callout; added render assertions for the recap, slip rows, and member rows.
- Updated the slump nudge input to carry `Checked` and `Flagged`, changed its tough-beat copy to "Nothing flagged on these. Every leg has to win, and that's hard.", and updated its fallback flagged copy and tests.
- Rewrote the glossary's `Process vs. Outcome` entry and analyzer-rules section, plus the matching analyzer, slips, record-book, and sandbox-replay docs.

### Task 10: Turn the grade table into the four cut bands and the matrix into flagged and…

- Replaced the Record Book transparency A–F grade table with four book-cut bands (`under $10`, `$10–19`, `$20–29`, `$30 and up`) built from checked slips' cut shares, showing all four Process vs. Outcome counts per band and leaving unchecked slips out.
- Rebuilt the Process vs. outcome matrix around flagged and not-flagged columns, with vertical placement by Won/Lost and horizontal placement inside each column by book cut; unchecked slips are hidden.
- Updated the units and member units chart popover labels to show the slip's `Cut ~$N` / `Cut <$1` chip instead of a Parlay letter or leg grade, and did the same for matrix popovers.
- Added tests for empty and unchecked transparency/matrix data, cut-band boundaries, column placement by cut, and the updated popover labels; updated `docs/concepts/record-book.md`.

### Phase review fix

- Deleted the unused `MemberBet.SlipCalloutCode` and `WeeklyCoOpSlip.CalloutCode` fields, their assignments, and their test assertions.
- Added unexported `cutDollars(share float64) int` in `internal/analyzer/cut.go` and routed `buildBookCut`, `CutShort`, and `CutBandIndex` through it.
- Removed the unreachable `grades.SlipSummaries` guard in `BuildTransparency` so the Red/clean/Green bucketing runs un-nested.
- Changed `makeSlipEntry` to take explicit `checked`, `flagged`, and `cutDollars` inputs and updated every call site.
- Rewrote the `RecordGrades.Slips` and `SlipEntry.ParlayGrade` comments to mark them as legacy-only until Phase 6 deletes them.

### Phase 6: Remove the letter and measure

Tasks:

- [x] Replace `ParlayGrade` with `BuildScore`, switch every `Letter == ""` check to `Scored`, and delete the letters, verdict tables, and old view types and partial. Confirm the captured suggestion output still matches. Remove `Parlay grade` from the glossary, and update the analyzer section and odds diagram in `ARCHITECTURE.md` and the remaining docs that name the grade.
- [x] Change the market report, its JSON, web page, and `cmd/eval` output to the cut bands, bump `eval.SnapshotVersion`, add the render test that finds no letters on any page, and replay a migrated copy of the clone, writing the callout rate and band counts into the handoff.

Phase totals: 1 checkpoints, 1m10s, $0.08, 5050220 input / 40525 output / 4772296 cache read / 0 cache write tokens

Checkpoints: sync Review fixes: 0 Integration checks: 0

#### Done

### Task 11: Replace `ParlayGrade` with `BuildScore`, switch every `Letter == ""` check to…

- Replaced analyzer `ParlayGrade` with the hidden `BuildScore` (`Scored`, `Score`, `Bloat`) on `SlipReview.Build`; deleted the letter bands, verdict tables, old row builders, and `ParlayLetter` while keeping `ScoreParlay` and `TicketHoldPct` results unchanged.
- Switched highlights, optimizer, starter bases, and replay from `Letter`/`Grade` to `Build.Scored`/`Build.Score`/`Build.Bloat`; kept the chance breakdown's vig-stack flag from `Cut.Share`.
- Removed the legacy `RecordGrades.Slips` map and `SlipEntry.ParlayGrade` field, plus the old tests that read replay letters.
- Deleted the unused `ParlayGradeView`, `parlay-grade` partial, `slip-review-row` partial, and its template registration; updated the in-app docs hub copy.
- Removed `Parlay grade` from `GLOSSARY.md`; updated the odds diagram and analyzer prose in `ARCHITECTURE.md` and the remaining living docs for the cut, callout, and hidden build score. Docs lint passes and the captured suggestion snapshot still matches.

### Task 12: Change the market report, its JSON, web page, and `cmd/eval` output to the cut bands…

- Replaced the market report's A–F parlay summary with `CutBandSummary` / `CutBandRow` (`cut_bands` JSON, `avg_cut_pct`) computed by `analyzer.CutBandLabels` and `analyzer.CutBandIndex` over the same seeded sampler, and bumped `eval.SnapshotVersion` from `v4` to `v5`.
- Changed `cmd/eval` text output, the `/docs/market-eval` view and template, and the eval/web tests to the four book-cut bands; removed the now-unused `gradeClass` helper.
- Added `TestNoLegacyParlayLettersOnRenderedPages`, which renders the slip, tray, Build, research, Record Book, recap, grading guide, and market report and rejects `Parlay A`–`Parlay F`, `Grade A`–`Grade F`, `Parlay grade`, and "Let it ride".
- Replayed a migrated copy of the 2026-12-29 clone: 31 checked slips of 37 graded slips, 2 callouts (2 of 31, both `callout_rip_off`), and cut bands of 2 / 19 / 6 / 4 for under $10, $10–19, $20–29, and $30 and up. The eval sampler reaches 8,750 synthetic slips on the same clone.
- Fixed an existing `unparam` lint failure in `addScreenshotSlip` so the lint gate passes.

### Phase review fix

- Gated `BuildChanceBreakdown`'s `vigStackImpact` call on `review.Build.Scored` so ungraded slips cannot set `HasVigDrag` or print the vig note from their cut alone, and added tests for an ungraded high-cut slip and a `ForViewer` high-cut subset.
- Deleted the dead `Explanation.Anchor` field, `ExplanationView.AnchorHref`, and the `explanationView` anchor branch.
- Commented `sampleParlayBand`'s graded-count gate to explain that it keeps the sampled slip set identical to the old A–F report.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main f8b045d → 35de1e6; resolved web/static/app.css, web/tailwind/input.css; folded 19 checkpoint(s)
- Recipe: ask
