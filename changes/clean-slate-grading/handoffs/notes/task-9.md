## Done

- `LegHighlight` now carries a `LegReport`; the no-slip strip keeps up to 3 A Value legs ranked by Value score then payout.
- The fit path ranks a 24-candidate Value pool, drops any candidate that adds a Red finding, and leads with candidates that add a Green finding, using that finding's title as the reason.
- Combos are built from A Value legs, keep only sets with no Red finding, and carry the Parlay grade plus its verdict; shootout and clock-drain labels come from their Green findings.
- Highlights render the two review pills on single legs and combo legs, share a new `parlay-grade` partial for the combo pill and receipt, and no longer render the Build Grade card or the implied-chance chip.
- Board, highlight, and handler tests cover the new ranking, and `analyzer.md`, `slips.md`, `docs-hub.md`, and `analyzer-rules.md` describe the current surfaces.

## Deviations

- The combo pool is A Value legs only, so the old B-grade stack-partner path and `isStackPartnerCandidate` are gone. The design says combos come from the cleanest builds and keep only sets with no Red finding.
- The fit pool ranks every priced candidate by Value score and caps at 24 before linting, rather than the old B-or-better prefilter, because the design ranks fits by Value and only Red removes a candidate.
- Deleted the handler tests whose only render surface was the Build Grade drawer on the highlights strip. `GradeView` and the `build-grade-l1` partial remain for the later deletion phase, but nothing renders them now.
- A bare spread with no two-way quote grades A because `price_thin` is an info row; the old tests that treated thin game lines as ungradable now expect them in the clean strip.

## Open issues

- `GradeView`, `build-grade-l1`, and their remaining view-shape tests are dead template code until Phase 5 removes them.
- A thin market can produce an A Value letter with a `price_thin` receipt. That follows the design, but it means "cleanest builds" is about price alone, not market depth.
- Combos still run a full `ReviewSlip` each, which computes pacing the strip does not show. It is cheap at the 12-leg pool cap, but Phase 5 can split out a parlay-only path if the budget tightens.
- The worker did not run the 375 px sandbox pass; the handler tests cover markup, not layout.

## Next-phase notes

- Reuse `parlay-grade` anywhere a Parlay grade needs a pill and receipt without the pacing and lint wrapper.
- Fit candidates now use `candidateLint`, which normalizes IDs the same way the old fit scorer did; keep that pattern if another surface scores a candidate against the open slip.
- `LegHighlightView` no longer has `Grade`, `ImpliedChance`, or `ImpliedHuman`; use `Review` for its pills.
- `slips.md` is still 650 lines against its 640-line budget. Fold the remaining stale pick-row and research prose into the docs cleanup rather than growing it further.

## Commit

Rank highlights by Value grade and the linter

The highlights strip now ranks clean legs by the Value grade and uses the construction linter to drop Red additions and lift Green ones. This keeps the old grade engine out of the last picking surface and makes the strip agree with the review pills shown everywhere else.
