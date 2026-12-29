## Done

- Amended `GLOSSARY.md` to lift `edge` and `+EV` from **Price tag**'s `_Avoid:_` line and added **Positive expected value (+EV)**, **Vig (hold)**, **Fair odds**, and **SGP tax**.
- Updated the tone rule in `AGENTS.md` and `## Tone` in `docs/concepts/analyzer.md` to allow clear `+EV` badges backed by a real market fair reference (>= 0.5%) paired with plain-language explainers.
- Added six layman's entries (`ev`, `vig`, `fair-odds`, `xyds`, `cpoe`, `sgp-tax`) to `glossaryEntries` in `internal/web/docs.go` (20 entries total).
- Updated `internal/web/docs_test.go` and `internal/web/docs_handlers_test.go` for the new slugs, filter matches (including `de-vig` matching `fair-odds` and `usage & efficiency`), and 20-term counts.

## Deviations

Kept the existing `key-numbers` slug in `glossaryEntries` instead of adding a duplicate `key-number` entry, so `/docs/glossary` does not show two cards for the same concept and existing deep links and tests stay valid.

## Open issues

`good-vibes docs lint` passes with 0 errors and reports expected `entries-unused` warnings for the four new `GLOSSARY.md` terms until Phase 4 updates the living docs that reference them.

## Next-phase notes

In Task 3's `term-tip` helper and templates, use `key-numbers` (plural) as the slug for key numbers. The other slugs from the design (`ev`, `vig`, `fair-odds`, `implied-prob`, `sgp-tax`, `xyds`, `epa`, `wopr`, `cpoe`) match verbatim.
