# Phase 2 fix

## Done
- Renamed the CSS test helper `sharedCSSTRule` to `sharedCSSRule` at its definition and call site in `web/embed_test.go`.

## Deviations
None.

## Open issues
None.

## Next-phase notes
The phase 2 review fixes stand as described in the prior fix note: chance pills wrap in narrow pick surfaces, price builders use `withoutChance()`, and shared pick-surface rules are matched by selector set with the 44px floor scoped to their body.

## Commit
refactor(web): fix shared CSS rule helper name

Keep the test helper name consistent with its sibling parser so the shared-surface assertions read clearly.
