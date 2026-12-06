# Phase 1: Phase 1: Shared ticket-card primitives and Research preview implied chance

## Done

### Task 1: Add `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`…

- Added `.ui-ticket-card`, `.ui-ticket-header`, `.ui-ticket-rows`, `.ui-ticket-row`, `.ui-ticket-ou-grid`, `.ui-ticket-cell`, and semantic cell-tint modifiers (`--good`, `--fair`, `--ripoff`, `--picked`) in `web/tailwind/input.css`, sharing card/border/shadow styling across `paper-turf`, `redzone`, and `almanac`.
- Added the non-interactive `leg-review-inline` partial in `web/templates/partials.html` with `data-leg-review`, `data-chance-pill`, and `data-value-pill` hooks suitable for use inside `<button>` cells.
- Added the delegated `[data-ticket-research-toggle]` click handler in `web/static/app.js` to toggle `aria-expanded` and `hidden` on sibling `[data-bet-preview-drawer]` containers.
- Regenerated `web/static/app.css` via `good-vibes verify generate` and added `TestTicketCardClassesCompiled` in `web/embed_test.go`.

### Task 2: Populate per-leg `ImpliedChance` on `BetPreviewView` in `internal/web/research.go` and…

- Added `ImpliedChance` to `BetPreviewView` in `internal/web/research.go` and populated it in `buildBetPreview` using `parlay.FormatChance(parlay.ImpliedProb(bet.Odds))`.
- Updated the `research-bet-preview` partial in `web/templates/partials.html` to render `{{.ImpliedChance}} implied` (`data-preview-implied`) alongside `Fair` edge in the book snapshot, best-price fallback, and standalone implied-chance row.
- Added assertions in `TestResearchBetPreviewPlayerProp` and `TestResearchBetPreviewGameLine` in `internal/web/research_test.go` verifying `data-preview-implied` and the rendered implied chance text.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `leg-review-inline` expects a `LegReviewView` context (`.Hit` and `.Value`), matching `leg-review-pills`.
- `[data-ticket-research-toggle]` looks up the nearest `.pick-line-group` or `.ui-ticket-row` ancestor and toggles `hidden` on its `[data-bet-preview-drawer]` child.

### Task 2

- `research-bet-preview` now displays each leg's implied chance (`data-preview-implied`), so Phase 2–4 surface migrations can safely remove per-leg `implied` text from compact primary rows.

## Files touched

- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, lint reused, changed: internal/web/research.go, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
