## Commit

fix(eval): skip single-leg Yellow findings in pair stats

All round-1 review issues are resolved: `buildLinterCorrelations` skips single-leg findings (`len(f.LegIDs) < 2`) with a regression test, and `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` match the updated Yellow rules and marginal `HitA * HitB` baseline. With the updated `good-vibes` binary installed, `good-vibes check` no longer reports a false-positive `high-level` error on `GLOSSARY.md`.
