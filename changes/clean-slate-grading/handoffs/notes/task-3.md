## Done

- Added `ParlayGrade`, `SlipReview`, and `ReviewSlip`, which grade every leg, fill each priced leg's payout share, and score the slip from the leg average, bloat, stacked hold, and Red construction findings.
- Added `SweatPacing` with Eastern-time windows from TNF through MNF, a kickoff-ordered line, and notes for a lone outside-Sunday leg or an all-early slate.
- Added `Catalog()` with guide sections, every Value and parlay explanation code, and every lint code. The engine and catalog now share code constants, so a new row cannot land in one and miss the other.
- Added parlay, pacing (October and November DST), catalog coverage, and tone-guard tests, and tightened the lint copy test to the stricter banned list.
- Added the glossary terms Parlay grade and Sweat pacing.

## Deviations

- The design's parlay verification said seven `+280` legs take the "full" bloat charge, but `-3 per leg past 3, cap -15` gives `-12` at seven legs; the cap starts at eight. Corrected the verification line to say 12 points.
- `vig_stack` rounds any hold above 25% up to the first charged point (ceiling), so a 26.5% ticket fires instead of truncating to zero.

## Open issues

- `ReviewSlip` skips a leg in pacing when its game is missing or its kickoff is zero. There is no window to assign, and the leg still grades.
- `Catalog()` is exported and tested but not wired into the docs hub; the hub phase should render entries and prepend `#` to each `Anchor`.
- Pacing phrasing beyond the design examples is generic: a single outside leg says "waits for Thursday night" or "the weekend", and two outside legs on different days say "wait for other days".
- The slip, tray, board, and research surfaces still read the old grades until the surface phase.

## Next-phase notes

- Call `analyzer.ReviewSlip(legs, games)` once per slip; it already runs `Lint`, so no separate linter call is needed.
- `ParlayGrade.Rows` carries the `conflicts` row with `Anchor: "construction-review"`, and `Rows` sum exactly to `Score`.
- `Catalog()` returns `Kind` as `section`, `value`, `parlay`, or `lint`; lint entries also carry `Severity`.
- `HitChance.PayoutShare` is filled by `ReviewSlip` and stays zero for unpriced legs.

## Commit

Add parlay grade, pacing, and catalog

The slip now has one review that combines leg reports, a whole-ticket grade, kickoff pacing, and construction findings. The catalog exposes the same codes the engine scores with so the grading guide cannot drift from the math.
