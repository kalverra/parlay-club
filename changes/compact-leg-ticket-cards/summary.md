---
slug: compact-leg-ticket-cards
run: 20261206-044510-compact-leg-ticket-cards
outcome: done
generated: 2026-12-06T05:11:09Z
---

# Run summary: compact-leg-ticket-cards

## Outcome

- Status: done
- Branch: compact-leg-ticket-cards
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 6 of 6
- Phases: 4
- Checkpoints: 6
- Duration: 24m46s
- Cost: $—
- Fresh input tokens: 824513
- Cache read tokens: 11112242
- Cache write tokens: 0
- Output tokens: 152205

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 12088960 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 24m45s | 100% |
| Gate checks | 1s | 0% |
| Other | 1s | 0% |

## Phases

### Phase 1: Shared ticket-card primitives and Research preview implied chance

Tasks:

- [x] Add `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`, `.ui-ticket-ou-grid`, `.ui-ticket-cell`, and semantic cell-tint modifiers (`--good`, `--fair`, `--ripoff`, `--picked`) across all three themes in `web/tailwind/input.css`, add the `leg-review-inline` helper in `web/templates/partials.html` and the `data-ticket-research-toggle` handler in `web/static/app.js`, regenerate `web/static/app.css` via `go generate ./...`, and verify compiled classes in `web/embed_test.go`.
- [x] Populate per-leg `ImpliedChance` on `BetPreviewView` in `internal/web/research.go` and render it in `research-bet-preview` (`web/templates/partials.html`), with assertions in `internal/web/research_test.go`.

Phase totals: 2 checkpoints, 3m3s, $—, 769655 input / 9515 output / 689388 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`…

- Added `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`, `.ui-ticket-ou-grid`, `.ui-ticket-cell`, and semantic cell-tint modifiers (`--good`, `--fair`, `--ripoff`, `--picked`) in `web/tailwind/input.css`, sharing card/border/shadow styling across `paper-turf`, `redzone`, and `almanac`.
- Added the non-interactive `leg-review-inline` partial in `web/templates/partials.html` with `data-leg-review`, `data-chance-pill`, and `data-value-pill` hooks suitable for use inside `<button>` cells.
- Added the delegated `[data-ticket-research-toggle]` click handler in `web/static/app.js` to toggle `aria-expanded` and `hidden` on sibling `[data-bet-preview-drawer]` containers.
- Regenerated `web/static/app.css` via `good-vibes verify generate` and added `TestTicketCardClassesCompiled` in `web/embed_test.go`.

### Task 2: Populate per-leg `ImpliedChance` on `BetPreviewView` in `internal/web/research.go` and…

- Added `ImpliedChance` to `BetPreviewView` in `internal/web/research.go` and populated it in `buildBetPreview` using `parlay.FormatChance(parlay.ImpliedProb(bet.Odds))`.
- Updated the `research-bet-preview` partial in `web/templates/partials.html` to render `{{.ImpliedChance}} implied` (`data-preview-implied`) alongside `Fair` edge in the book snapshot, best-price fallback, and standalone implied-chance row.
- Added assertions in `TestResearchBetPreviewPlayerProp` and `TestResearchBetPreviewGameLine` in `internal/web/research_test.go` verifying `data-preview-implied` and the rendered implied chance text.

### Phase 2: Pick board ticket cards (player props, game lines, Anytime TD)

Tasks:

- [x] Migrate `pick-detail` player cards and paired O/U `pick-line-group` / `pick-ou-option` rows in `web/templates/partials.html` to the 3-column divided ticket-card layout (market/line + Research toggle in Col 1, tinted Over/Under button cells with embedded Hit chance and Price tag in Cols 2–3, full-width sub-strips for split-book badges, drift notices, combo warnings, and lazy Research drawer), removing per-leg `implied` text from primary buttons; update `internal/web/pick_test.go` and `internal/web/research_test.go` and regenerate `web/static/app.css`.
- [x] Migrate non-O/U game lines (Spread, Moneyline, Team Total) and single-option sections (Anytime TD, `pick-option`) in `web/templates/partials.html` onto divided ticket-card rows with tinted selectable cells and full-width inline Research/warning strips; update `internal/web/pick_test.go` and regenerate `web/static/app.css`.

Phase totals: 2 checkpoints, 12m46s, $—, 3627672 input / 52800 output / 3384774 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Migrate `pick-detail` player cards and paired O/U `pick-line-group` / `pick-ou-option`…

- Migrated `pick-detail` `.Lines` and `.Players` sections in `web/templates/partials.html` to `.ui-ticket-card` + `.ui-ticket-rows` containers with `.ui-ticket-header` for player identity.
- Migrated paired O/U `pick-line-group` and `pick-ou-option` rows to the 3-column `.ui-ticket-ou-grid` layout with Col 1 market/line + `data-ticket-research-toggle` button, Cols 2-3 tinted `.ui-ticket-cell` buttons (`--good`, `--fair`, `--ripoff`, `--picked`) embedding `leg-review-inline`, and no per-leg `implied` text on primary buttons.
- Hoisted split-book badges, drift notices (`Sync line`), combo warnings, and the lazy `[data-bet-preview-drawer]` / `[data-bet-preview-body]` container into full-width sub-strips below `.ui-ticket-ou-grid`.
- Added `.ui-ticket-rows > .pick-line-group` divider rules in `web/tailwind/input.css`, regenerated `web/static/app.css`, and updated assertions in `internal/web/pick_test.go` and `internal/web/research_test.go`.

### Task 4: Migrate non-O/U game lines (Spread, Moneyline, Team Total) and single-option sections…

- Added `.ui-ticket-single-grid` and `.ui-ticket-cell--flush` in `web/tailwind/input.css` and regenerated `web/static/app.css` via `good-vibes verify generate`.
- Migrated non-O/U `pick-line-group` rows (Spread, Moneyline, and single-option Anytime TD) in `web/templates/partials.html` onto `.ui-ticket-ou-grid` / `.ui-ticket-single-grid` with shared `pick-ticket-cell`, `pick-cell-body`, and `pick-drift-strip` helpers, plus full-width split-line, drift, combo-warning, and lazy Research drawer strips.
- Migrated `pick-option` and `pick-detail` `.Options` ("Group by Grade") onto `.ui-ticket-card` / `.ui-ticket-rows` / `.pick-grade-row.ui-ticket-row` with tinted flush cells, inline `leg-review-inline` pills, and Research drawer support, removing per-leg `implied` and `tap to ...` copy from primary buttons.
- Updated `internal/web/pick_test.go`, `internal/web/research_test.go`, and `internal/web/help_bubble_test.go` for the new ticket-card markup and added `TestPickTicketCardsForNonOULinesAnytimeTDAndGrade`.

### Phase 3: Board highlights, suggested parlays, and Research explorer

Tasks:

- [x] Migrate board highlights (`data-highlight-leg`), suggested parlay leg lists (`data-highlight-parlay`), and Research explorer bet cards in `web/templates/partials.html` to divided ticket-card rows, moving per-leg implied chance off the primary row while keeping `+ Add`, split-book badges, combined parlay implied chance, and inline Research previews intact; update `internal/web/research_test.go` and `internal/web/pick_test.go` and regenerate `web/static/app.css`.

Phase totals: 1 checkpoints, 2m56s, $—, 3555536 input / 48992 output / 3304260 cache read / 0 cache write tokens

Checkpoints: task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Migrate board highlights (`data-highlight-leg`), suggested parlay leg lists…

- Migrated board highlights (`data-highlight-leg`) and suggested parlay leg lists (`data-highlight-parlay`) in `web/templates/partials.html` into `.ui-ticket-card` / `.ui-ticket-rows` / `.ui-ticket-row` via a shared `highlight-leg-row` helper, keeping `+ Add`, `Add all`, split-book badges, combined parlay implied chance, and inline `bet-research-control` previews intact.
- Migrated Research explorer bet cards in `web/templates/partials.html` into a divided `.ui-ticket-card` > `.ui-ticket-rows` feed with tinted right-hand odds/review cells (`ui-ticket-cell--good`, `--fair`, `--ripoff`), `+ Add`, split-book badges, and full-width `Why this line?` drawers, while removing per-leg `implied` text from the primary row.
- Regenerated `web/static/app.css` via `good-vibes verify generate`.
- Updated `internal/web/research_test.go` and `internal/web/pick_test.go` (including `TestHighlightsStripTicketCardAndParlayLayout`) to assert divided ticket-card markup, cell tints, preserved `CombinedImplied` on suggested parlays, and omission of per-leg `implied` text.

### Phase 4: Slip legs, pick tray, and shared slip

Tasks:

- [x] Migrate slip leg lists (`#slip-panel`), pick tray (`#pick-tray`), and public shared slip legs (`data-share-leg`) in `web/templates/partials.html` to `.ui-ticket-rows` divided ticket rows, removing per-leg implied chance from primary rows while keeping combined parlay implied chance on slip totals and dock intact; update `internal/web/slips_test.go`, `internal/web/analyzer_test.go`, `internal/web/share_test.go`, and `internal/web/pick_test.go` and regenerate `web/static/app.css`.

Phase totals: 1 checkpoints, 5m33s, $—, 1991946 input / 20449 output / 1866910 cache read / 0 cache write tokens

Checkpoints: task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Migrate slip leg lists (`#slip-panel`), pick tray (`#pick-tray`), and public shared…

- Migrated `#slip-panel` live game leg lists and member leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row` inside flush `.ui-slip-card` containers, removing per-leg `implied` text and its per-leg help bubble while keeping combined parlay implied chance on slip totals.
- Migrated `#pick-tray` leg lists in `web/templates/partials.html` to `.ui-ticket-rows` / `.ui-ticket-row`, keeping combined parlay implied chance on `#pick-dock`.
- Migrated public shared slip leg lists (`data-share-leg`) in `web/templates/partials.html` (both live and non-live views) to `.ui-ticket-rows` / `.ui-ticket-row` and removed per-leg `implied` text.
- Updated `internal/web/slips_test.go`, `internal/web/pick_test.go`, `internal/web/share_test.go`, and `internal/web/analyzer_test.go`, and regenerated `web/static/app.css`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
