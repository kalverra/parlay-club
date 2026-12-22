## Commit

fix(slips): Remove dead highlights block and stale docs

The GRADED branch still carried an unused `#slip-highlights` block left over from splitting it out of OPEN, and the schema, slips, and routes docs contradicted the removed risk-vote flow and updated sibling switcher placement. Cleaning these up keeps the template free of dead markup and keeps living docs accurate for the current behavior.
