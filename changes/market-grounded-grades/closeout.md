# Close-out

## Overview

```mermaid
flowchart LR
  NFL["Real nflverse outcomes"] --> Train["Offline Python training (no synthetic market)"]
  Archive["Response archive (pre-kickoff lines)"] --> Export["cmd/eval --export-lines"]
  Export -->|"--real-lines (chronological 60/40)"| Train
  Train --> Artifact["v2.json.gz + parity vectors"]
  Archive --> GateEval["cmd/eval --write-gates (weeks > CalWeeks)"]
  Artifact -->|"ArtifactSHA256"| GateEval
  GateEval --> Gates["gates.json (shipped empty: explain-only)"]
  Market["FairRef (Tier 1-3, Tier 4 same-book two-way, ATD est)"] --> Grade["EngineV2: evToPriceScore + script + unpriced risk"]
  Market -->|"none"| Thin["ThinData (no letter)"]
  Gates -->|"passed"| Blend["Bounded MaxLeanShift blend"]
  Blend --> Grade
  Artifact --> Lean["ModelLean (explain-only until gate passes)"]
  Gates -->|"missing / failed"| Lean
  Grade --> UI["Glance card, drawer (3 meters + Book cut + Why the line is here), Highlights"]
  Lean --> UI
  Thin --> UI
```

## Consequences

- **Easier:** Every point on a Build Grade traces to a market price, script interaction, or unpriced risk with a plain-English sentence, multi-leg parlays no longer pay a leg-count penalty, and model claims carry explicit archive provenance bound to `ArtifactSHA256`.
- **Harder:** Props lacking a sharp quote or a same-book two-way pair now show `ThinData` instead of a model-derived letter, and unlocking model influence on letters requires exporting real archived lines, retraining, and passing an out-of-sample gate run of at least 250 legs strictly after `CalWeeks`.
- **Revisit:** `V2Config.PriceCurveAnchors` and `AnytimeTDTypicalHold` once production snapshot evals report real band hit rates, and whether one-sided prop markets need measured `one_way_est` holds if `ThinData` rates run high.

## Alternatives considered

- **Keep the four-pillar rollup and retune weights:** Rejected because fixed pillar defaults (Stability 82, Context 75) flattened game-line grades and left the unproven prop model steering `Price & Vig`.
- **Drop the prop model entirely:** Rejected because distributional curves power median/range explanations and can still earn bounded letter weight (`MaxLeanShift`) once a market clears the real-line gate.
- **Buy historical prop odds:** Rejected to avoid spending scarce API credits on data the response archive already captures before kickoff.
- **Fit the real-line gate in Python:** Rejected because Go market-mode replay already runs production signals and leak-free snapshot selection.
- **Pair opposite sides across different books for Tier 4 `two_way`:** Rejected because cross-book pairs understate the vig; Tier 4 de-vigs only same-book two-sided quotes at the exact line.

## Implementation notes

- Retraining ran against the local nflverse cache without `--real-lines`, so all seven prop markets currently ship as `insufficient` and `gates.json` ships with empty `markets` (explain-only).
- `EngineV1` and its additive `GradeRubricFor` slip factors (`parlay_drag`, `chalk_drag`) were kept intact for v1/v2 comparison tests.
- Same-game copula correlation still derives from real nflverse outcome co-movement rather than market prices; its real-line SGP check requires at least 100 real same-game pairs and currently reports `insufficient`.
- The production-snapshot smoke run (`mise run eval-prod -- --all --mode market`) and live phone-width UI check against prod data were not executed in this worktree, so live `ThinData` share and letter spread remain unmeasured.

## Follow-ups

- Run `mise run eval-prod -- --all --mode market` on a production Litestream snapshot to measure the `FairSource` mix, per-market letter distribution, and A-band hit rate; if prop `ThinData` exceeds ~30%, propose measured per-market `one_way_est` holds.
- Run the export → train → gate pipeline (`cmd/eval --export-lines`, `ml.export --real-lines`, `cmd/eval --write-gates`) against the production archive once ≥ 250 settled real-line legs per market accumulate after `CalWeeks`.
- Tune `V2Config.PriceCurveAnchors` and `V2Config.AnytimeTDTypicalHold` using observed band calibration and `LineMove` metrics in Grading Results.
