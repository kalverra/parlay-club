# Phase 3: Phase 3: Switch the board, explorer, research, and highlights

## Done

### Task 7: Replace `Row.Grade` with `Row.Report`, move board sort and group to the Value letter, and render the two pills on board rows and the explorer, with board and explorer tests.

- Replaced `Row.Grade analyzer.LegGrade` with `Row.Report analyzer.LegReport`; `ScoreRows(rows, games)` now calls
  `analyzer.GradeLeg` and fills both the hit chance and the Value grade.
- Board detail sort and group read `Report.Value` for buckets, scores, line groups, player groups, and the game-card
  grade distribution.
- Board options render `leg-review-pills` in place of the old Build Grade card, and the explorer plus its related cards
  use the same pills through `ResearchCardView.Review`.
- The explorer's grade facets, grade sort, and matchup fallback now read the Value letter and score; `ValueReason` names
  the top non-zero value row for the card reason.
- Updated board and web tests for the new reports and pills, and removed the last board-side `#leg-grades` help-bubble
  requirement.

### Task 8: Render the research bet page with both pills and receipts plus the Line context list (wind and rain, injury status, last-5 median vs. line, matchup rank), removing the build-grade, pillar, and factor blocks, with handler tests.

- The research bet page now renders the chance and value pills with their receipts through `leg-review-pills`, using `analyzer.GradeLeg` and `board.ValueReason`.
- Removed the Build Grade pill, pillar grid, warning cards, and the lower `Grade & analyzer` breakdown with its factor rows.
- Added a **Line context** card with plain facts: forecast wind/rain, player injury status, last-5 median vs. the line, and the opponent's matchup rank.
- Game-market bets reuse the same card for the forecast and the opponent's overall EPA rank from Team context; player bets read the player and nflverse loaders already loaded for research.
- Handler tests cover the pills, receipts, line facts, ordering, and the absence of the removed blocks.

### Task 9: Rank highlights by Value grade and the linter (drop Red, lift Green), keeping the latency budget test green, and update `docs/concepts/analyzer.md` highlights section and the board and research concept docs.

- `LegHighlight` now carries a `LegReport`; the no-slip strip keeps up to 3 A Value legs ranked by Value score then payout.
- The fit path ranks a 24-candidate Value pool, drops any candidate that adds a Red finding, and leads with candidates that add a Green finding, using that finding's title as the reason.
- Combos are built from A Value legs, keep only sets with no Red finding, and carry the Parlay grade plus its verdict; shootout and clock-drain labels come from their Green findings.
- Highlights render the two review pills on single legs and combo legs, share a new `parlay-grade` partial for the combo pill and receipt, and no longer render the Build Grade card or the implied-chance chip.
- Board, highlight, and handler tests cover the new ranking, and `analyzer.md`, `slips.md`, `docs-hub.md`, and `analyzer-rules.md` describe the current surfaces.

## Deviations

### Task 7

- `Explore` still accepts the board stats map so existing callers and tests keep their shape, but the parameter is now
  deliberately ignored. Dropping it touches every research handler call and belongs with the later research cleanup.
- The explorer reason still uses a new `ValueReason` while the per-bet page keeps `ExploreReason` on `LegGrade`; the two
  unify when that page switches in the next task.

### Task 8

- The old research warning list is gone instead of sitting beside the new facts, because the facts it carried are what the Line context list now shows. `betWarnings` and `AnalyzerWarningView` went with it.
- `board.ExploreReason` is deleted. The bet page now uses `board.ValueReason`, as the board and explorer already do, so one rule names the top value row everywhere.

### Task 9

- The combo pool is A Value legs only, so the old B-grade stack-partner path and `isStackPartnerCandidate` are gone. The design says combos come from the cleanest builds and keep only sets with no Red finding.
- The fit pool ranks every priced candidate by Value score and caps at 24 before linting, rather than the old B-or-better prefilter, because the design ranks fits by Value and only Red removes a candidate.
- Deleted the handler tests whose only render surface was the Build Grade drawer on the highlights strip. `GradeView` and the `build-grade-l1` partial remain for the later deletion phase, but nothing renders them now.
- A bare spread with no two-way quote grades A because `price_thin` is an info row; the old tests that treated thin game lines as ungradable now expect them in the clean strip.

## Open issues

### Task 7

- Board rows and explorer cards still print the human implied percentage ("52% implied") beside the chance pill, which
  can differ from the no-vig chance. The docs phase should decide whether one label goes away.
- The research bet page still renders `GradeView`, its Build Grade breakdown, and `ExploreReason`. Only its related-card
  strip moved to the new pills because it shares `ResearchCardView`.
- The highlights strip and its `LegHighlight.Grade` still rank with the old engine and build-grade card until the next
  task.
- Game-card grade badges now count Value letters. The `data-game-a-grade-count` hook and "A-grade" copy are unchanged.

### Task 8

- Game-market bets have no player injury or last-5 median row; the Team context card still owns those injury details.
- The summary still prints the implied percentage beside the odds even though the chance pill is now there. The docs pass should decide whether that duplicate goes away.
- `GradeView` and the build-grade partials remain for slips, record pages, and the highlights strip until their later phases.

### Task 9

- `GradeView`, `build-grade-l1`, and their remaining view-shape tests are dead template code until Phase 5 removes them.
- A thin market can produce an A Value letter with a `price_thin` receipt. That follows the design, but it means "cleanest builds" is about price alone, not market depth.
- Combos still run a full `ReviewSlip` each, which computes pacing the strip does not show. It is cheap at the 12-leg pool cap, but Phase 5 can split out a parlay-only path if the budget tightens.
- The worker did not run the 375 px sandbox pass; the handler tests cover markup, not layout.

## Next-phase notes

### Task 7

- Reuse `legReviewView` and `leg-review-pills` on the bet page; `analyzer.GradeLeg(analyzerLeg, game, true)` returns the
  `LegReport` those partials need.
- `ResearchCardView` no longer has `Grade`, `GradeDisplay`, `GradeDescriptor`, `GradeScore`, or `GradeClass`; use
  `Review` anywhere another template reads those fields.
- When highlights move over, replace `ExploreReason` with `ValueReason` and delete the `LegGrade` variant.

### Task 8

- Reuse `leg-review-pills` and `analyzer.GradeLeg` for the highlights strip; `Review` is the field shape those templates expect.
- Use `board.ValueReason` anywhere a per-leg reason is still needed.
- `AnalyzerWarningView` is gone. `AnalyzerLegView` stays because construction banners use it.
- `buildLineContext` is specific to the bet page and does not need a shared abstraction.

### Task 9

- Reuse `parlay-grade` anywhere a Parlay grade needs a pill and receipt without the pacing and lint wrapper.
- Fit candidates now use `candidateLint`, which normalizes IDs the same way the old fit scorer did; keep that pattern if another surface scores a candidate against the open slip.
- `LegHighlightView` no longer has `Grade`, `ImpliedChance`, or `ImpliedHuman`; use `Review` for its pills.
- `slips.md` is still 650 lines against its 640-line budget. Fold the remaining stale pick-row and research prose into the docs cleanup rather than growing it further.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/board/board.go`
- `internal/board/board_internal_test.go`
- `internal/board/board_test.go`
- `internal/board/explorer.go`
- `internal/board/explorer_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: generate 400ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
