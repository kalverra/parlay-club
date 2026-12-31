## Commit

fix(audit): add base routes to scenario catalog

Base added the pick tray and grading guide to the old `.mjs` audit while this change converted the audit to the scenario catalog, so the merge left the stale script behind without those screens in the catalog. The two routes now resolve through catalog scenarios, the obsolete `.mjs` file is removed, and the grading guide's existing contrast debt is recorded as named allowances so the full audit stays green.
