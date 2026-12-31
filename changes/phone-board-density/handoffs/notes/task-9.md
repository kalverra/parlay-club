## Done

- Wrote `docs/concepts/phone-ui.md` covering the `360 × 800` / `412 × 915` / `448 × 997` / `640px+` viewport ladder, vertical and horizontal budgets, compact shell, shared density tokens and primitives, `44px` touch floor with `::after` hit areas, wrap-not-truncate identities and labeled split lines, pick-board geometry, and CSS layer-ordering invariants.
- Amended `ARCHITECTURE.md` under Cross-cutting concerns with `### Phone-first layout and density`, a Mermaid diagram of the viewport ladder, shared primitives, and the two enforcement gates, linking to the new concept doc.
- Ran `good-vibes docs index` to add Phone-first UI to `docs/llms.txt`, and `good-vibes docs lint` plus `rumdl check`; both new and changed docs pass cleanly.

## Deviations

- Documented the actual `.ui-chip--compact::after` hit area (`inset: -0.5rem 0`) and `.ui-row-item` padding (`0.375rem 0.625rem`) from `web/tailwind/input.css` rather than the design draft's `-0.375rem 0` example.
- Omitted the literal `scripts/phone-audit.mjs` path code span from the living doc because the script lands in Task 10 and `good-vibes docs lint` rejects nonexistent paths; the doc refers to `mise run phone-audit` instead.
- Added a `budget.max_spans_per_100_lines` override with a reason to `phone-ui.md` because documenting exact selectors and token values exceeds the default concept code-span limit.

## Open issues

- `good-vibes docs lint` still reports 2 unrelated errors in `docs/guides/local-dev.md` and `docs/reference/prod-clone.md` for the missing `data/prod-clone/` path in this worktree; `ARCHITECTURE.md` and `docs/concepts/phone-ui.md` report no findings.
- The living doc and Architecture diagram describe the `mise run phone-audit` and Go contract guard enforcement gates that Task 10 implements; they should stay in sync with the final script and test names.

## Next-phase notes

- Add `scripts/phone-audit.mjs` and `mise run phone-audit` matching the documented contract: core routes at `360 × 800`, `412 × 915`, and `448 × 997` across themes; fail on horizontal overflow, pick rows `> 64px` (`> 80px` wrapped at `360px`), pick cells under `44px`, clipped primary names, and first market card top offset `> 128px` at `412 × 915`.
- The audit touch check should count expanded `::after` hit extensions from `.ui-chip--compact`, `.ui-segmented > button/a/.ui-segmented-item`, `.ui-help-bubble`, and `.ui-switch`, and account for `.ui-strip:has(.ui-chip--compact)` padding; decide exclusions for inline text links and SVG chart points.
- Task 10 can restore the `scripts/phone-audit.mjs` code span in `docs/concepts/phone-ui.md` once the file exists; if the doc grows further, adjust its code-span budget override with a reason.
- Keep the `### Phone-first layout and density` heading anchor stable because `phone-ui.md` links to `ARCHITECTURE.md#phone-first-layout-and-density`.

## Commit

docs(ui): document phone-first UI contract

Phone density rules lived only in code and tests, so future screens could drift back to desktop spacing, clipped names, or tiny targets. The living doc and architecture amendment now record the viewport ladder, budgets, shared primitives, touch hit areas, and CSS layer-ordering constraints, with an explicit contract for the automated phone audit.
