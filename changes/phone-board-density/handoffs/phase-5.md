# Phase 5: Phase 5: Enshrine phone-first contract in docs and automated phone audit

## Done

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

## Deviations

### Task 9

- Documented the actual `.ui-chip--compact::after` hit area (`inset: -0.5rem 0`) and `.ui-row-item` padding (`0.375rem 0.625rem`) from `web/tailwind/input.css` rather than the design draft's `-0.375rem 0` example.
- Omitted the literal `scripts/phone-audit.mjs` path code span from the living doc because the script lands in Task 10 and `good-vibes docs lint` rejects nonexistent paths; the doc refers to `mise run phone-audit` instead.
- Added a `budget.max_spans_per_100_lines` override with a reason to `phone-ui.md` because documenting exact selectors and token values exceeds the default concept code-span limit.

### Task 10

- The design's "first market card within ~120px of the viewport top" is still unreachable because the 48px app header plus the pick-page slip title and 44px boost bar sit above `#pick-detail` (flagged in the Phase 2 handoff). The audit measures the first market card offset from `#pick-detail`'s top; with the featured shelf hidden below `sm`, it is `103px` at `412 × 915` and `125px` at `360 × 800` across all five themes. `docs/concepts/phone-ui.md` now states this budget explicitly.
- The audit enforces the `128px` first-card offset at all three viewports rather than only `412 × 915`; every viewport and theme passes.

## Open issues

### Task 9

- `good-vibes docs lint` still reports 2 unrelated errors in `docs/guides/local-dev.md` and `docs/reference/prod-clone.md` for the missing `data/prod-clone/` path in this worktree; `ARCHITECTURE.md` and `docs/concepts/phone-ui.md` report no findings.
- The living doc and Architecture diagram describe the `mise run phone-audit` and Go contract guard enforcement gates that Task 10 implements; they should stay in sync with the final script and test names.

### Task 10

- `scripts/phone-audit.mjs` requires a local Chrome/Chromium binary (or `CHROME_BIN`) and builds an ephemeral server under the ignored `tmp/` directory; CI must provide a Chrome binary if this check moves into automation.
- `good-vibes docs lint` still reports the two pre-existing missing `data/prod-clone/` path errors in `docs/guides/local-dev.md` and `docs/reference/prod-clone.md`; no findings in `phone-ui.md` or `ARCHITECTURE.md`.
- The audit checks pick cells rather than every interactive control's touch target; broader touch auditing with inline-link/`::after` exclusions remains future work.

## Next-phase notes

### Task 9

- Add `scripts/phone-audit.mjs` and `mise run phone-audit` matching the documented contract: core routes at `360 × 800`, `412 × 915`, and `448 × 997` across themes; fail on horizontal overflow, pick rows `> 64px` (`> 80px` wrapped at `360px`), pick cells under `44px`, clipped primary names, and first market card top offset `> 128px` at `412 × 915`.
- The audit touch check should count expanded `::after` hit extensions from `.ui-chip--compact`, `.ui-segmented > button/a/.ui-segmented-item`, `.ui-help-bubble`, and `.ui-switch`, and account for `.ui-strip:has(.ui-chip--compact)` padding; decide exclusions for inline text links and SVG chart points.
- Task 10 can restore the `scripts/phone-audit.mjs` code span in `docs/concepts/phone-ui.md` once the file exists; if the doc grows further, adjust its code-span budget override with a reason.
- Keep the `### Phone-first layout and density` heading anchor stable because `phone-ui.md` links to `ARCHITECTURE.md#phone-first-layout-and-density`.

### Task 10

- Keep `#pick-detail`, `[data-section]`, `.pick-line-group`, `.ui-ticket-cell` / `.ui-market-btn`, and `.ui-identity-wrap` selectors in sync with `scripts/phone-audit.mjs` if pick-board markup changes.
- Run `mise run phone-audit -- --all-themes` for the full five-theme sweep; plain `mise run phone-audit` keeps the faster `paper-turf` + `almanac` check.
- If the pick shell later hides the slip title and boost bar on phone detail, the audit's first-card check can move from a `#pick-detail`-relative offset to a viewport-absolute offset.

### Phase review fix

None beyond the handoff notes already recorded for this phase.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/phone-ui.md`
- `docs/llms.txt`
- `internal/web/template_components_test.go`
- `mise.toml`
- `scripts/phone-audit.mjs`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-9, task-10, phase-5-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 3.9s, test 6.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
