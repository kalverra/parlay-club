## Done

- Amended **Build grade** and added **Fair reference** in `GLOSSARY.md` to reflect price against `FairRef`, script fit, and unpriced risk (no priced-in context).
- Updated `docs/concepts/analyzer.md` for `Kind` (`explains` vs `unpriced`), `Against` / glance-card `Heads up` line, "Why the line is here", display-only `Hit Chance`, single chalk payout note in `Price & Vig`, and the three Layer 3 Why popovers + Model Card.
- Updated `docs/reference/analyzer-rules.md` for the 11-overlay `DefaultContextOverlays` table (with `Kind` and `model_market_divergence` removed), `ContextRadar` ("Why the line is here", capped at 4), `Hit Chance`, and current `EngineV2` pillar rollup weights and caps.
- Updated `docs/concepts/docs-hub.md` (with `/docs/grading` section/bubble anchors and "Why the line is here" framing) and `docs/concepts/slips.md` (drawer and pillar bar descriptions).

## Deviations

None.

## Open issues

- `EngineV2` still uses `Context & Traps` and the weighted pillar rollup (`65%/35%`, `55%/15%/30%`, `50%/30%/20%`) until the Phase 2/3 tasks replace the weighted rollup with `evToPriceScore` plus explained factors and gated model leans; `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` document the current worktree behavior.

## Next-phase notes

- When gated model leans (`ModelLean`, `gates.json`) and score-plus-explained-factors replace the weighted rollup, update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, and `web/templates/analyzer_guide.html` together.

## Commit

Update grading docs and glossary for Phase 2

Align the glossary, analyzer concept and reference docs, docs-hub bubble anchors, and slips concept doc with market-grounded fair references, unpriced-only risk caps, Hit Chance, and Why the line is here.
