# Phase 3: Phase 3: Turn findings into picture rows

## Done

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

## Deviations

### Task 6

- The design table listed `"3 in one game"` for both `one_game_pile` and `same_game_parlay`; `one_game_pile` now builds its count dynamically (`N in one game`) and `same_game_parlay` uses `"2 in one game"`, so the label matches the slip. The catalog holds example labels (`3 in one game`, `2 in one game`).
- `injured_player` uses the listed status (`Out`, `Doubtful`, and so on) as its finding `Short`; the catalog row uses the static example `Injury status` because it cannot know a slip's status.
- Weather detail says `heavy rain` instead of the old decimal rainfall so every `Detail` ends in exactly one period; wind, gust, and snow values stay.
- Updated existing web tests that asserted the old owner- or selection-bearing `Detail` text; owner leg links arrive in the next task.

### Task 7

- The design typed `Callout` without `Kind`; added it (with `book` for Rip Off and `crowded` for bloat) so the analyzer still owns the symbol kind rather than deriving it in templates.
- Note chips are plain neutral spans with a title/aria label, not disclosures, since the design asks for small chips beside the cut and no full sentence until tapped; only leg-link rows open.
- Updated `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` as well as the named `slips.md` and `phone-ui.md`, because their surface descriptions still named paragraph notes and the straight-math line.
- Raised `docs/concepts/slips.md`'s line budget from 940 to 960 with a reason, following the analyzer budget precedent; `good-vibes docs lint` reports zero errors.
- Added the pick-tray route to `scripts/phone-audit.mjs` so the changed tray is checked at all three phone widths going forward.

## Open issues

### Task 6

- The callout body still renders no leg chips or pictures; the next task's `leg-link` rows will show named legs and owners when opened.
- `LintView` does not expose `Kind` or `Short` to slip and tray templates yet; the next task will wire the symbols and row labels.
- Guide linter rows show the new short label but no kind symbol yet; the next task can map `LintKind` to symbols there too.

### Task 7

- On a revealed Versus slip, a finding that names another player's leg is intentionally dropped from the viewer's rows and callout by `ForTicket`; a player whose only conflict crosses tickets gets no callout after reveal.
- `leg-link` opened leg chips still link to `#slip-leg-{id}` even when a Co-Op teammate's leg is not in the tray list, so that anchor may not exist on the tray surface.
- The old `parlay-grade` partial and `ParlayGrade` remain for Phase 6 cleanup.

## Next-phase notes

### Task 6

- Use `LintFinding.Kind` and `.Short` for symbols and labels; `CatalogEntry` carries `.LintKind` and `.Short`, and `GuideLintView` carries `.Kind` and `.Short`.
- The same-game sentence is gone from findings; the cut receipt note is the single place for it.
- Tests updated for the new detail copy include `TestPickTrayHeadsUpLinesCarryAnalyzerCopy`, `TestPickTrayRendersReviewAndRefreshesOnTrayUpdates`, `TestSlipPanelCalloutShowsShortLabelAndDetail`, and `TestPickTrayShowsOnlyConstructionFindingsOnYourLegs`; the leg-link task should assert owners through the opened rows instead.

### Task 7

- Phase 4's Fair Price badge removal should leave `leg-value-pill` and the new leg symbols untouched; the tray summary still renders the Price tag pill until Phase 4 changes it.
- Reusable view types: `LegLinkView` (with `Pics`, `MorePics`, `Callout`), `LintSymbolView`, and `CalloutView` embedding `LegLinkView`; `SlipReviewView` carries `Notes`, `Rows`, and `MoreRows` populated by `finalizeTicketCheck`.
- Render markers: `data-leg-link`, `data-leg-link-detail`, `data-leg-link-leg`, `data-leg-link-legs`, `data-leg-link-more`, `data-leg-link-more-list`, `data-leg-link-more-pics`, `data-note-chip`, `data-leg-symbol`, `data-leg-visual-compact`.
- `PickDockView` no longer has `HasSameGameLegs`/`SlipNotes` and `buildTrayLegs` returns two values; `legVisualsFor` resolves visuals for every visible finding leg via the slip media index.

### Phase review fix

`LegLinkView` now always carries `SeverityLabel` for findings and callouts, and the `leg-link` partial renders it both as screen-reader text in the closed row and as a visual header in the opened body.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/phone-ui.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/callout.go`
- `internal/analyzer/catalog.go`
- `internal/analyzer/cut_callout_test.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/rules.go`
- `internal/refresh/refresh_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/leg_link_test.go`
- `internal/web/leg_visual.go`
- `internal/web/pick.go`
- `internal/web/pick_boost_test.go`
- `internal/web/pick_test.go`
- `internal/web/pick_tray_row_test.go`
- `internal/web/research_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`
- `internal/web/slips.go`
- `internal/web/ticket_check_test.go`
- `scripts/phone-audit.mjs`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/analyzer_guide.html`
- `web/templates/media.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, phase-3-review-2
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint 2.8s, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
