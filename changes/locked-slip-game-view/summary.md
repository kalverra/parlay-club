---
slug: locked-slip-game-view
run: 20261213-174406-locked-slip-game-view
outcome: done
generated: 2026-12-13T18:06:16Z
---

# Run summary: locked-slip-game-view

## Outcome

- Status: done
- Branch: locked-slip-game-view
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 21m17s
- Cost: $—
- Fresh input tokens: 1188840
- Cache read tokens: 14756437
- Cache write tokens: 0
- Output tokens: 143997

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 12060128 | $— |
| gemini-4-neon-medium | 4029146 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 16m21s | 77% |
| Gate checks | 18s | 1% |
| Review | 3m2s | 14% |
| Other | 1m36s | 8% |

## Phases

### Phase 1: Game-grouped locked legs and header decluttering

Tasks:

- [x] Add `LockedGameGroup` (`LockedGames` and `LegCount` on `SlipView`, `OwnerFirstName` on `LegView`) and `buildLockedGames` in `internal/web/slips.go` for pre-kickoff locked slips—sorting games by kickoff ascending with unlinked picks in a trailing `"Other legs"` group and game-line legs ahead of props—update the locked `#slip-panel` card in `web/templates/partials.html` to render game sections with matchup/kickoff headers, compact picker attribution, and `#slip-leg-{{.ID}}` anchors, and add unit and handler tests in `internal/web/slips_test.go`.
- [x] Trim pre-lock header and leg chrome on the locked `#slip-panel` in `web/templates/partials.html`: fold a voted `RiskVotes` result into a compact header badge (`data-risk-vote` / `data-risk-resolved`) and omit when unvoted, show `N legs · M members` in the header subline, move single-slip `+ New slip` into the `⋯` overflow menu, switch locked `Research` controls to `"Pill" false`, update affected tests in `internal/web/slips_test.go` and `internal/web/next_test.go`, and update `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 4m20s, $—, 3587111 input / 32698 output / 3346693 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `LockedGameGroup` (`LockedGames` and `LegCount` on `SlipView`, `OwnerFirstName` on…

- Added `LockedGameGroup`, `SlipView.LockedGames`, `SlipView.LegCount`, and `LegView.OwnerFirstName` in `internal/web/slips.go`, plus `buildLockedGames` to group pre-kickoff locked slip legs by game in ascending kickoff order with unlinked legs in a trailing `"Other legs"` group and game-line markets (`SPREAD`, `TOTAL`, `MONEYLINE`, `ML`, `TEAM_TOTAL`) sorted ahead of player props.
- Updated the pre-kickoff locked `#slip-panel` card in `web/templates/partials.html` to iterate `.Slip.LockedGames` with matchup logos, kickoff `<time>` headers, `#slip-leg-{{.ID}}` anchors, leading odds, and compact `h-5 w-5` picker avatar + `OwnerFirstName` attribution.
- Added unit tests (`TestBuildLockedGamesSortingAndOtherLegs` in `internal/web/slips_unit_test.go`) and handler tests (`TestLockedSlipGroupsByGameInKickoffOrder` in `internal/web/slips_test.go`) covering full-page and panel renders, kickoff ordering, game-line-first ordering, and open-slip regression.

### Task 2: Trim pre-lock header and leg chrome on the locked `#slip-panel` in…

- Folded the pre-kickoff locked `RiskVotes` result into a compact header badge (`data-risk-vote`, `data-risk-resolved`, `aria-label="Final slip risk vote"`) in `web/templates/partials.html`, omitting it when unvoted and removing the full-width `Slip risk vibe` bar.
- Updated the locked `#slip-panel` header subline to `N legs · M members` (with singular/plural handling) and moved single-slip `+ New slip` into the `⋯` overflow menu.
- Switched locked `Research` controls in `web/templates/partials.html` to `"Pill" false`.
- Updated `internal/web/slips_test.go` and `internal/web/next_test.go` to assert the header subline, overflow `+ New slip`, voted/unvoted risk badge behavior, and non-pill `Research` controls.
- Updated `docs/concepts/slips.md` to match the decluttered pre-kickoff locked card header, overflow menu, and risk-vibe badge.

### Phase 2: Persist unplaced book line moves (`original_line` and sync)

Tasks:

- [x] Add migration `internal/db/migrations/0035_leg_original_line.sql` (`original_line REAL`), wire `OriginalLine` into `db.Leg` queries and `Store.SyncLegLine` in `internal/db/legs.go` with tests in `internal/db/legs_test.go`, and update `docs/reference/schema.md`.
- [x] Add `syncUnplacedLegLines` (and token-safe selection line replacement) in `internal/refresh/leg_lines.go`, invoke it after odds upserts before `publishWeek` in `internal/refresh/sources.go` and `internal/refresh/research.go`, enforcing `Placed == 0`, pre-kickoff, and FD/DK agreement or single-book rules (clearing `original_line` if a line returns to its original value), and add tests covering consensus, single-book, split-book, placed freeze, and auto-grading against the updated line.

Phase totals: 2 checkpoints, 4m1s, $—, 2457127 input / 34686 output / 2259473 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add migration `internal/db/migrations/0035_leg_original_line.sql`…

- Added `internal/db/migrations/0035_leg_original_line.sql` adding nullable `original_line REAL` to `legs`.
- Wired `OriginalLine *float64` into `db.Leg`, `legColumns`, `CreateLeg`, `scanLeg`, and `PendingLegsOnFinalGames`, and added `Store.SyncLegLine` in `internal/db/legs.go`.
- Added `TestSyncLegLine` and `OriginalLine` coverage in `internal/db/legs_test.go`, and bumped the expected schema version to `35` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented `0035_leg_original_line.sql` and `legs.original_line` in `docs/reference/schema.md`.

### Task 4: Add `syncUnplacedLegLines` (and token-safe selection line replacement) in…

- Added `syncUnplacedLegLines` and `replaceSelectionLine` in `internal/refresh/leg_lines.go` to persist pre-kickoff consensus or single-book line moves into `legs` when `Placed == 0`, clearing `original_line` back to `NULL` if a line reverts to its original value.
- Wired `syncUnplacedLegLines` after odds upserts and before `publishWeek` in `internal/refresh/sources.go` (`commitWeekLinesEnrich`, `publishOdds`) and `internal/refresh/research.go` (`writeOddsProps`).
- Added unit and integration tests in `internal/refresh/leg_lines_test.go` covering token-safe selection replacement, consensus moves and reverts, single-book prop moves, split-book non-mutation, placement and kickoff freezes, and auto-grading against the updated line.

### Phase 3: Directional drift indicator and calmer export footer

Tasks:

- [x] Add `LegDriftView`, `LegDrifts`, `MovedLegCount`, and `mergeExportDrifts` in `internal/web/export.go` plus persisted `OriginalLine` drift construction and `attachExportDrifts` in `internal/web/slips.go` (called in both `show` and `renderPanel`), render the compact directional pill (`↑` / `↓`, `data-leg-drift`) right next to the leg's selection and a single quiet `N line(s) moved since lock` note in the inline combined `#slip-export` footer in `web/templates/partials.html`, and update tests in `internal/web/export_test.go` and `internal/web/slips_test.go`.
- [x] Calm the inline injury-protection callout in `#slip-export` (`web/templates/partials.html` and `internal/web/protection.go`) to a compact neutral-surface single-line callout with a subtle verdict accent, ensure non-inline and fallback export blocks retain book-attributed drift and manual notes, verify with handler tests in `internal/web/export_test.go`, and update `docs/concepts/export.md`.

Phase totals: 3 checkpoints, 12m31s, $—, 9794572 input / 73449 output / 9076411 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `LegDriftView`, `LegDrifts`, `MovedLegCount`, and `mergeExportDrifts` in…

- Added `LegDriftView`, `ExportView.LegDrifts`, `ExportView.MovedLegCount`, `mergeExportDrifts`, and `countMovedLegs` in `internal/web/export.go` to aggregate live sportsbook line moves (`FD`, `DK`, `FD & DK`, or split-book) and count unique moved legs across persisted and live drift.
- Added `LegView.Drift`, `buildLegDrift` (for persisted `OriginalLine` moves), and `attachExportDrifts` in `internal/web/slips.go`, wired into `renderSlip` and `renderPanel`.
- Updated `web/templates/partials.html` to render the directional drift pill (`data-leg-drift`) beside each locked leg's selection and replaced duplicated per-book `Book at ...` lines in the inline combined `#slip-export` footer with a single `N line(s) moved since lock` (`data-export-drift-summary`) line.
- Updated `internal/web/export_test.go` and added unit and handler tests in `internal/web/slips_unit_test.go` and `internal/web/slips_test.go`; verified `good-vibes verify format`, `lint`, and `test` pass.

### Task 6: Calm the inline injury-protection callout in `#slip-export`…

- Replaced `BadgeClass` with `DotClass` on `ProtectionAdviceView` in `internal/web/protection.go` so `take`, `borderline`, and `skip` verdicts map to `bg-positive`, `bg-warning`, and `bg-ink-muted` dot accents.
- Updated `#slip-export` in `web/templates/partials.html` to render `.Protection` as a compact neutral-surface (`border-line bg-surface`) single-row wrapping callout with the verdict dot, keeping the sportsbook buttons primary.
- Updated `TestExportCardProtectionAdvice` and added `TestExportCardNonInlineAndFallbackRetainBookDriftAndManualNotes` in `internal/web/export_test.go` to verify the calm protection callout and confirm non-inline (Live mode) and fallback (non-combined) export blocks retain book-attributed drift and manual notes.
- Updated `docs/concepts/export.md` to describe the neutral-surface protection callout, the inline `N line(s) moved since lock` summary, and the fallback/non-inline per-book drift and manual notes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
