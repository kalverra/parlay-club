## Done

- Added Go contract guards in `internal/web/template_components_test.go` for the shared phone shell gutters, compact expanded-hit-area primitives, and wrap-not-truncate primary pick-board identities with labeled `DK`/`FD` split lines; replaced the last two pick-detail player header `truncate` classes with `.ui-identity-wrap`.
- Hid the pick-detail featured game shelf below `sm` so phones reach the sticky header and market cards without a 409px shelf.
- Added zero-dependency `scripts/phone-audit.mjs` and `mise run phone-audit` in `mise.toml`: boots an ephemeral `SUNDAY_SANDBOX=1` server, signs in as Ada, discovers the seeded group/slip/game/share routes, and checks 13 core routes at `360 × 800`, `412 × 915`, and `448 × 997` across themes (default `paper-turf` + `almanac`, `--all-themes` for all five) for horizontal overflow, pick-row height (`<= 64px`, `<= 80px` at `360px`), pick-cell height (`>= 44px`), clipped primary names, and first market card offset (`<= 128px`).
- Restored the `scripts/phone-audit.mjs` reference in `docs/concepts/phone-ui.md` and documented the pick-detail-relative first-card budget and desktop-only game shelf.
- Verified `go test -short ./...`, `mise run phone-audit`, and `mise run phone-audit -- --all-themes` pass.

## Deviations

- The design's "first market card within ~120px of the viewport top" is still unreachable because the 48px app header plus the pick-page slip title and 44px boost bar sit above `#pick-detail` (flagged in the Phase 2 handoff). The audit measures the first market card offset from `#pick-detail`'s top; with the featured shelf hidden below `sm`, it is `103px` at `412 × 915` and `125px` at `360 × 800` across all five themes. `docs/concepts/phone-ui.md` now states this budget explicitly.
- The audit enforces the `128px` first-card offset at all three viewports rather than only `412 × 915`; every viewport and theme passes.

## Open issues

- `scripts/phone-audit.mjs` requires a local Chrome/Chromium binary (or `CHROME_BIN`) and builds an ephemeral server under the ignored `tmp/` directory; CI must provide a Chrome binary if this check moves into automation.
- `good-vibes docs lint` still reports the two pre-existing missing `data/prod-clone/` path errors in `docs/guides/local-dev.md` and `docs/reference/prod-clone.md`; no findings in `phone-ui.md` or `ARCHITECTURE.md`.
- The audit checks pick cells rather than every interactive control's touch target; broader touch auditing with inline-link/`::after` exclusions remains future work.

## Next-phase notes

- Keep `#pick-detail`, `[data-section]`, `.pick-line-group`, `.ui-ticket-cell` / `.ui-market-btn`, and `.ui-identity-wrap` selectors in sync with `scripts/phone-audit.mjs` if pick-board markup changes.
- Run `mise run phone-audit -- --all-themes` for the full five-theme sweep; plain `mise run phone-audit` keeps the faster `paper-turf` + `almanac` check.
- If the pick shell later hides the slip title and boost bar on phone detail, the audit's first-card check can move from a `#pick-detail`-relative offset to a viewport-absolute offset.

## Commit

test(ui): add phone contract guards and audit

Phone density rules lived in scattered templates and hand checks, so regressions in gutters, clipped pick identities, or row geometry could slip back in. The new template CSS guards and headless-Chrome audit make the viewport ladder and pick-board budgets repeatable across themes.
