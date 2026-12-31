---
slug: phone-board-density
run: 20261231-014922-phone-board-density
outcome: done
generated: 2026-12-31T03:14:40Z
---

# Run summary: phone-board-density

## Outcome

- Status: done
- Branch: phone-board-density
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 10 of 10
- Phases: 5
- Checkpoints: 15
- Duration: 1h23m
- Cost: $1.18
- Fresh input tokens: 4865422
- Cache read tokens: 96103325
- Cache write tokens: 0
- Output tokens: 528579

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 94304703 | $1.18 |
| gemini-4-neon-medium | 7192623 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 57m23s | 68% |
| Worker commands | 10m26s | 12% |
| Worker other | 1m51s | 2% |
| Gate checks | 3m7s | 4% |
| Review | 11m5s | 13% |
| Other | 4s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `for pair in 412:915 360:800 448:997` | other | 4 | 3m6s |
| `go test -short ./...` | test | 5 | 46s |
| `python3 - <<'PY' from pathlib import Path p=Path('/tmp/pc-measure.mjs') s=p.read_text() s=s.replace("const port = 19222` | other | 1 | 30s |
| `for pair in 412:915 360:800` | other | 1 | 20s |
| `go generate ./... && go test -short ./internal/web/...` | other | 3 | 19s |

Duplicate work:

- `go test -short ./...`: 5 runs, 46s; the gate ran `test` 13 times, 1m53s.
## Phases

### Phase 1: Phone-first shell, shared density primitives, and sandbox presets

Tasks:

- [x] Add phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`, `--card-pad-y`, `--stack-gap`) and shared primitives (`.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-chip--compact`, compact `.ui-segmented` with `44px` expanded hit areas, `.ui-identity-wrap`) in `web/tailwind/input.css`, preserving `@layer components` ordering and regenerating `web/static/app.css`, with CSS contract tests in `internal/web/template_components_test.go`.
- [x] Tighten `web/templates/layout.html` for phones (`h-12 sm:h-14` header, `px-2.5 pt-2.5 sm:px-4 sm:pt-4` main container, keeping `44px` header buttons and dock/tab-bar clearance intact) and update `web/templates/sandbox_phone.html` to default to `412 × 915` and include the `360 × 800` compact floor preset, updating `internal/web/layout_test.go` and sandbox phone tests.

Phase totals: 2 checkpoints, 6m10s, $0.08, 4174958 input / 31060 output / 3766655 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`…

- Added phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`, `--card-pad-y`, `--stack-gap`) on a separate `:root` rule before `@layer components`, widening at `640px`, so the existing navigation geometry `:root` rule stays byte-for-byte intact.
- Added shared `@layer components` primitives `.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-identity-wrap`, compact `.ui-chip--compact`, and compact `.ui-segmented` items with expanded `::after` hit areas.
- Added `.ui-strip:has(.ui-chip--compact)` padding/margin compensation so scrolling strips do not clip expanded hit boxes.
- Regenerated `web/static/app.css` and added `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` guarding tokens, primitives, primitive/semantic ordering, and layer order.

### Task 2: Tighten `web/templates/layout.html` for phones (`h-12 sm:h-14` header…

- Trimmed the site header to `h-12 sm:h-14` and the main content container to `px-2.5 pt-2.5 sm:px-4 sm:pt-4` in `web/templates/layout.html`, keeping the `h-11` header controls and fixed dock/tab-bar clearance intact.
- Updated `web/templates/sandbox_phone.html` to default to the Pixel 8/9 `412 × 915` viewport, added the `360 × 800` compact floor preset, and bumped the stored-size key to `pc_sandbox_phone_size_v3`.
- Added `TestLayoutUsesPhoneCompactShell` in `internal/web/layout_test.go` and updated the sandbox phone endpoint assertions in `cmd/server/sandbox_test.go` for the new default and presets.
- Updated the sandbox phone viewport references in `docs/guides/local-dev.md`, `docs/reference/routes.md`, `docs/reference/sandbox-replay.md`, and `docs/reference/prod-clone.md`.

### Phase 2: Pick board game view and slate density

Tasks:

- [x] Rebuild phone pick rows in `web/tailwind/input.css`, `web/templates/partials.html` (`pick-line-group`, `pick-ou-cell-body`, `pick-market-btn-body`, `pick-cell-body`), and `web/templates/media.html` (`split-line-inline`): full-name wrapping identity column (portrait hidden `< 640px`), labeled `DK`/`FD` split-line text inline with position/team, and two-line `96×48px` pick cells keeping `>= 44px` touch targets, Hit chance beside price, and locked/graded parity, updating pick-board tests in `internal/web/`.
- [x] Compress `pick-detail` sticky chrome (`top-12 sm:top-14`, single-row header, `.ui-chip--compact` market tabs, and header-integrated `Filters` disclosure keeping `data-keep-open="detail-filters"`) so the first market card starts within `~120px` at `412px`, and tighten `pick-slate` game cards and signal/window chip strips while staying under the `150 KB` HTML ceiling.

Phase totals: 4 checkpoints, 31m28s, $0.41, 36498628 input / 181410 output / 34872523 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 3: Rebuild phone pick rows in `web/tailwind/input.css`, `web/templates/partials.html`…

- Rebuilt phone pick row geometry in `web/tailwind/input.css`: `minmax(0, 1fr) 6rem 6rem` / `6rem` grids, `96×48px` two-line pick cells with `2.75rem` minimum height, compact row padding, tighter in-cell odds padding, and regenerated `web/static/app.css`.
- Reworked `pick-line-group` in `web/templates/partials.html` so portraits hide below `640px`, names and market labels use `.ui-identity-wrap` instead of `truncate`, and position/team, shared lines, split lines, and movement pills sit on the wrapping metadata subline.
- Added `split-line-inline` in `web/templates/media.html` to render home-book-first, text-labeled `DK 232.5 · FD 234.5` with `data-split-line` / `data-split-line-book`, keeping shared-line `data-live-key="pick-line:{{.ID}}"` on the metadata line.
- Updated `pick-ou-cell-body`, `pick-market-btn-body`, and `pick-cell-body` to keep side/line on line one and a `flex-nowrap` compact Hit chance pill beside the price on line two, preserving chance pills, predictive pick classes, and locked/graded row parity.
- Updated `internal/web/pick_test.go`, added phone row and CSS geometry tests in `internal/web/template_components_test.go`, and verified via headless Chrome against the Sunday sandbox that rows stay `57–59px` (`<=79px` with a wrapped long name and split line at 360px) with zero horizontal overflow across all five themes at `360`, `412`, and `448px`.

### Task 4: Compress `pick-detail` sticky chrome (`top-12 sm:top-14`, single-row header…

- Rebuilt `pick-detail` sticky chrome with `top-12 sm:top-14`, a single-row header (icon back link, matchup, kickoff/venue, `Filters`/`Refresh`/`Research` compact triggers), compact market tabs, and an overlaid filter panel integrated into the header. Sticky chrome drops from `176px` to `95px` at `412px`.
- Kept the filter disclosure contract intact inside the header: `data-keep-open="detail-filters"` and `data-detail-filters` stay on the `<details>`, with the same team/group/sort controls and push URLs.
- Tightened `pick-slate` cards to `.ui-card-pad`, wrapped the matchup with `.ui-identity-wrap`, and replaced the stacked `<dl>` line rows with one compact inline Spread/Total/Moneyline strip plus compact grade/top-props row.
- Switched signal chips, window chips, slate refresh, and detail tabs/filter actions to `.ui-chip--compact` with expanded hit areas; updated `TestPickControlsMeetTheTouchTarget` and the market-strip assertion in `static_test.go`, and regenerated `web/static/app.css`.
- Verified in headless Chrome against the Sunday sandbox at `360 × 800`, `412 × 915`, and `448 × 997`: no document horizontal overflow, `44px` detail header row at `412`/`448` (`66px` wrapped at `360`), filter panel fits within the viewport, and pick-board/Research HTML budgets stay green.

### Phase review fix

- Changed the `pick-detail` `Filters` disclosure wrapper and active `<summary>` from page-background tokens to `text-ink` / `text-chrome-muted` so the chip and panel stay readable on `bg-accent-soft` and `bg-surface` in the dark-page/light-card themes.
- Branched the disclosure chevron on `.FiltersActive` (`text-ink-muted` on the light active chip, `text-chrome-muted` on the dark inactive chrome chip) so both states keep contrast.
- Replaced `text-page-ink`, `text-page-muted`, and `hover:text-page-ink` with `text-ink`, `text-ink-muted`, and `hover:text-ink` on every label, filter link, summary, and color-key row inside the disclosure panel.
- Widened the `pick-slate` Signals/Windows chip wrapper from `space-y-1` to `space-y-2` so the compact chips' expanded `44px` hit areas meet in the gap instead of overlapping the visible chips above.

### Phase 3: Core Sunday screens density sweep

Tasks:

- [x] Conform `web/templates/week.html`, `web/templates/pickem.html`, and `web/templates/live.html` + `live-panel` in `web/templates/partials.html` to `.ui-card-pad`, compact single-row headers, `.ui-chip--compact` strips, hairline list rows, and `.ui-identity-wrap` for primary names and matchups, updating affected tests in `internal/web/`.
- [x] Conform `web/templates/slip.html`, `web/templates/slip_manage.html`, `web/templates/share.html`, and `slip-panel`, `pick-tray`, and `pick-dock` in `web/templates/partials.html` to the same compact phone padding, wrapped primary leg identities, and sleek `44px`-hit sibling/filter controls, keeping all tests green.

Phase totals: 3 checkpoints, 17m7s, $0.24, 22200356 input / 114375 output / 21262082 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 5: Conform `web/templates/week.html`, `web/templates/pickem.html`, and…

- Conformed `week.html` to a compact wrapping title/action bar, `.ui-card-pad` summary cards, tighter spotlight ticket-stub layout, hairline `.ui-row-list` / `.ui-row-item` recent slips rows, wrapped primary names, and a `44px`-tall schedule select.
- Conformed `pickem.html` to a compact header, `.ui-chip--compact` week strip, tighter progress card and bar, hairline `.ui-row-list` game list with `min-h-11` choice buttons, and wrapped team/dialog names.
- Conformed `live.html` and `live-panel` to a compact single-row header (`Live`, status badge, compact `Alive only` chip), hairline versus standings and Upcoming lists, wrapped slip/matchup/selection names, and compact `Open slip`, research, and play-marker hit areas.
- Tightened `.ui-mode-banner` and `.ui-ticket-stub` phone padding in shared CSS while reopening the original spacing at `640px`; updated affected tests and regenerated `web/static/app.css`.
- Verified `go test -short ./internal/web` passes after the sweep.

### Task 6: Conform `web/templates/slip.html`, `web/templates/slip_manage.html`…

- Conformed `slip.html`, `slip_manage.html`, and `share.html` to phone-compact spacing (`.ui-card-pad`, `space-y-2.5 sm:space-y-3/4`), wrapped slip/selection/member identities with `.ui-identity-wrap`, and moved the slip-type toggle onto `.ui-segmented` and manage shortcuts onto `.ui-chip--compact`.
- Conformed `slip-panel` in `partials.html`: sibling switcher links now use compact chips inside the scroll strip (expanded `44px` hit areas), slip headers use `.ui-card-pad` with wrapped titles, header Share/overflow/Refresh/wager controls gained compact chip or expanded hit areas, and leg rows/names/selection text wrap instead of truncating.
- Tightened `versus-board` and `slip-share-view` cards, hairlines, headers, and leg rows while removing truncation from primary identities; added compact spacing to `slip-export`, `slip-activity`, and the share dialog controls.
- Conformed `pick-tray` padding, stake chips (`.ui-chip--compact`), wrapped `.ui-leg-name`, footer, and primary actions; tightened `.ui-dock-bar` phone padding in shared CSS while restoring `1rem` inline padding from `640px`.
- Updated `layout_test.go` (placeholder slip heading) and `export_test.go` (export card padding), regenerated `web/static/app.css`, and verified `go test -short ./...` passes.

### Phase review fix

- Changed the Live summary strip counts on the page canvas from `text-ink-muted` to `text-page-muted` in `web/templates/partials.html`, and asserted the token in `TestPageCanvasViewsUsePageInkTokens`.
- Changed the wrapped Preview stake chip group from `gap-1.5` to `gap-x-1.5 gap-y-2` so compact-chip `::after` hit areas no longer overlap between wrapped rows.
- Regenerated `web/static/app.css` and verified `go test -short ./...` and `golangci-lint run ./...` stay green.

### Phase 4: Research, Record Book, Bankroll, Recap, and Club screens density sweep

Tasks:

- [x] Conform Research templates (`web/templates/research_bet.html`, `research_game.html`, `research_player.html`, `player.html`, and research partials in `web/templates/partials.html`) and Record Book templates (`record.html`, `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`) to `.ui-card-pad`, compact headers, compact `.ui-segmented` controls, hairline rows, and wrapped names while staying under Research's `150 KB` budget.
- [x] Conform `web/templates/bankroll.html`, `web/templates/recap.html`, `web/templates/groups.html`, and `web/templates/profile.html` to the shared phone density primitives and verify html2canvas Recap capture and existing tests pass.

Phase totals: 3 checkpoints, 12m27s, $0.20, 17826673 input / 80235 output / 16924271 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 7: Conform Research templates (`web/templates/research_bet.html`, `research_game.html`…

- Conformed Research templates (`research_bet.html`, `research_game.html`, `research_player.html`, `player.html`, and the research/game/player partials) to `.ui-card-pad`, compact headers and spacing, wrapped primary names, compact market-selector chips, hairlines for player match and research line lists, and `44px` controls for details summaries, selects, and dialog close/actions.
- Conformed Record Book templates (`record.html`, `record_group.html`, `record_member.html`, `record_parts.html`, `record_profile.html`) to compact headers with season selects on the same row, `.ui-segmented` mode controls, `.ui-card-pad` totals/charts/stat cards, `.ui-row-list` / `.ui-row-item` standings and history rows, compact week-member chips, and wrapped member/slip/selection names.
- Preserved all existing template hooks (`data-record-*`, `data-match-log*`, `data-transparency-*`, `data-chart-*`, `data-player-*`, `data-bet-preview*`, and HTMX targets) and kept Research/DOM output leaner by removing repeated card padding classes.
- Updated the exact class assertions in `layout_test.go` (Record Book heading) and `record_group_layout_test.go` (phone standings list), and verified `go test -short ./internal/web/...` passes.

### Task 8: Conform `web/templates/bankroll.html`, `web/templates/recap.html`…

- Conformed `bankroll.html`, `recap.html`, `groups.html`, and `profile.html` to `.ui-card-pad`, compact header/spacing rhythm, `.ui-identity-wrap` for primary names and titles, hairline `.ui-row-list` / `.ui-row-item` lists for ledger entries, Kelly samples, and club members, and `>= 44px` controls including radio tiles, inputs, selects, and inline profile links.
- Switched Bankroll's base-unit presets to `.ui-chip--compact` with `gap-y-2` separation, tightened the settings panels and Recap's share card, and moved Recap's Share Recap and Open Record Book controls onto shared `.ui-btn` classes.
- Updated affected class assertions in `bankroll_test.go`, `slips_test.go`, `contrast_test.go`, `static_test.go`, and `template_components_test.go`.
- Verified `#recap-share-card` html2canvas capture in headless Chrome at `412 × 915` against the synthetic sandbox Week 8 recap: captures rendered non-empty 784px-wide canvases in `paper-turf`, `almanac`, and `redzone` with no horizontal overflow (`scrollWidth = 412`).
- Verified `go test -short ./...` passes across the repository.

### Phase review fix

- Wrapped the mobile Price Tags rows in `record_parts.html` in a `.ui-card.ui-row-list.overflow-hidden` container so rows sit on the card surface with hairline dividers instead of on the page canvas.
- Added `ui-row-item` (and the shared compact `gap-2.5 sm:gap-3` spacing) to `record-versus-slip-rows` so Versus history rows get the dividers drawn by their `.ui-row-list` parent.
- Ran the Record and template tests in `internal/web`; they pass.

### Phase 5: Enshrine phone-first contract in docs and automated phone audit

Tasks:

- [x] Write `docs/concepts/phone-ui.md` documenting the viewport ladder (`360 / 412 / 448 / 640+`), vertical budgets (`<= 120px` first item, `<= 64px` repeated rows), `44px` touch floor and expanded hit-area pattern, wrap-not-truncate rule, shared density primitives, and CSS layer-ordering invariants; amend `ARCHITECTURE.md` to add a `### Phone-first layout and density` cross-cutting section linking to it; run `good-vibes docs index` and `good-vibes docs lint`.
- [x] Add Go contract guards in `internal/web/template_components_test.go` (shared phone gutters, compact-hit-area primitives, no `truncate` on primary pick-board identities) and add `scripts/phone-audit.mjs` + `mise run phone-audit` in `mise.toml` to assert zero horizontal overflow, pick-row height `<= 64px` (`<= 80px` wrapped), first-card top offset `<= 128px`, `>= 44px` pick cells, and zero clipped player names at `360 × 800`, `412 × 915`, and `448 × 997` across all five themes.

Phase totals: 3 checkpoints, 15m47s, $0.25, 20055760 input / 115513 output / 19117232 cache read / 0 cache write tokens

Checkpoints: task-9, task-10, phase-5-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 9: Write `docs/concepts/phone-ui.md` documenting the viewport ladder…

- Wrote `docs/concepts/phone-ui.md` covering the `360 × 800` / `412 × 915` / `448 × 997` / `640px+` viewport ladder, vertical and horizontal budgets, compact shell, shared density tokens and primitives, `44px` touch floor with `::after` hit areas, wrap-not-truncate identities and labeled split lines, pick-board geometry, and CSS layer-ordering invariants.
- Amended `ARCHITECTURE.md` under Cross-cutting concerns with `### Phone-first layout and density`, a Mermaid diagram of the viewport ladder, shared primitives, and the two enforcement gates, linking to the new concept doc.
- Ran `good-vibes docs index` to add Phone-first UI to `docs/llms.txt`, and `good-vibes docs lint` plus `rumdl check`; both new and changed docs pass cleanly.

### Task 10: Add Go contract guards in `internal/web/template_components_test.go` (shared phone…

- Added Go contract guards in `internal/web/template_components_test.go` for the shared phone shell gutters, compact expanded-hit-area primitives, and wrap-not-truncate primary pick-board identities with labeled `DK`/`FD` split lines; replaced the last two pick-detail player header `truncate` classes with `.ui-identity-wrap`.
- Hid the pick-detail featured game shelf below `sm` so phones reach the sticky header and market cards without a 409px shelf.
- Added zero-dependency `scripts/phone-audit.mjs` and `mise run phone-audit` in `mise.toml`: boots an ephemeral `SUNDAY_SANDBOX=1` server, signs in as Ada, discovers the seeded group/slip/game/share routes, and checks 13 core routes at `360 × 800`, `412 × 915`, and `448 × 997` across themes (default `paper-turf` + `almanac`, `--all-themes` for all five) for horizontal overflow, pick-row height (`<= 64px`, `<= 80px` at `360px`), pick-cell height (`>= 44px`), clipped primary names, and first market card offset (`<= 128px`).
- Restored the `scripts/phone-audit.mjs` reference in `docs/concepts/phone-ui.md` and documented the pick-detail-relative first-card budget and desktop-only game shelf.
- Verified `go test -short ./...`, `mise run phone-audit`, and `mise run phone-audit -- --all-themes` pass.

### Phase review fix

- Corrected `docs/concepts/phone-ui.md` to name the split-line attribute `data-split-line-book` to match the templates and tests.
- Made `CDP.once` return a cancellable `{ promise, cancel }` handle and taught `navigate` to cancel the load listener and swallow its rejection when `Page.navigate` throws or returns `errorText`.
- Moved the `.ui-strip:has(.ui-chip--compact)` compensation assertion into `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` and rewrote `TestTemplatesUseCompactHitAreaPrimitives` to assert template usage of `ui-strip`, `ui-chip--compact`, and `ui-segmented`, removing the duplicated CSS pin.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
