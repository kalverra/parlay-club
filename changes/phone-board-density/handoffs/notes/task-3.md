## Done

- Rebuilt phone pick row geometry in `web/tailwind/input.css`: `minmax(0, 1fr) 6rem 6rem` / `6rem` grids, `96×48px` two-line pick cells with `2.75rem` minimum height, compact row padding, tighter in-cell odds padding, and regenerated `web/static/app.css`.
- Reworked `pick-line-group` in `web/templates/partials.html` so portraits hide below `640px`, names and market labels use `.ui-identity-wrap` instead of `truncate`, and position/team, shared lines, split lines, and movement pills sit on the wrapping metadata subline.
- Added `split-line-inline` in `web/templates/media.html` to render home-book-first, text-labeled `DK 232.5 · FD 234.5` with `data-split-line` / `data-split-line-book`, keeping shared-line `data-live-key="pick-line:{{.ID}}"` on the metadata line.
- Updated `pick-ou-cell-body`, `pick-market-btn-body`, and `pick-cell-body` to keep side/line on line one and a `flex-nowrap` compact Hit chance pill beside the price on line two, preserving chance pills, predictive pick classes, and locked/graded row parity.
- Updated `internal/web/pick_test.go`, added phone row and CSS geometry tests in `internal/web/template_components_test.go`, and verified via headless Chrome against the Sunday sandbox that rows stay `57–59px` (`<=79px` with a wrapped long name and split line at 360px) with zero horizontal overflow across all five themes at `360`, `412`, and `448px`.

## Deviations

- The design's `96px` cells could not fit the visible phrase `52% implied` beside a price at `12px`; the compact pick-cell pill now shows the percent visually while keeping `implied` in `title` and `aria-label`, and the full wording remains everywhere else. Each cell also uses tighter horizontal odds padding (`0.125rem`) to keep three/four-character chances inside `96px`.
- To keep a long wrapped name plus `POS · TEAM · DK … · FD …` within the `64px` row budget at `412px` and the `80px` budget at `360px`, the pick identity column dropped its trailing `pr-1` and name/meta gaps, and the metadata line uses `gap-x-0.5` with no vertical gap when split-line metadata wraps.

## Open issues

- `pick-detail` sticky chrome still uses `top-14`, and its header filters row is not yet collapsed; that belongs to the next Phase 2 task.
- Split-line metadata wrapping on `360px` long-name rows is close to the `80px` ceiling; future pick-detail chrome changes should not add extra vertical padding to these rows.
- `.ui-ticket-cell .ui-odds` / `.ui-market-btn .ui-odds` now override horizontal badge padding inside cells only; other odds badges keep their original padding.

## Next-phase notes

- The next task should switch `pick-detail` sticky chrome to `top-12 sm:top-14`, compact the header/tabs, and integrate the `Filters` disclosure while preserving `data-keep-open="detail-filters"` and `data-detail-filters`.
- `pick-slate` still uses stacked `<dl>` line rows and full-height signal/window chips; tighten those in the next task while preserving the `150 KB` HTML ceiling.
- Pick rows are now on the shared density primitives; use `.ui-card-pad`, `.ui-chip--compact`, and `.ui-identity-wrap` for the remaining screen sweeps.

## Commit

feat(ui): rebuild dense phone pick rows

Give every pick row full-width wrapped identities, labeled split-book lines, and two-line 96px cells so phones show the chance beside every price without clipping or shrinking tap targets.
