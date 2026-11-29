# Task 4 notes

## Done

- Redefined **Build grade** so a slip's grade covers price, script, and unpriced risk while a leg's grade is its fit on a
  slip of two or more graded legs and its price on its own.
- Added **Leg fit**: the leave-one-out chance the leg hits given the rest of the slip times the payout it adds, scored on
  the same curve as a standalone price, with no fit for thin legs or one-leg slips.
- Added **Leg role**: the Odd one out, Passenger, Stack piece, Anchor, Payout kicker, and Lone wolf tags, assigned first
  match from fit signals and never changing a letter grade.
- Kept the glossary's term uniqueness and `_Avoid:_` lines; `good-vibes docs lint` reports no glossary warnings.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 4 can point user-facing copy at these terms; the definitions match `LegFit` and `LegRole.Label()` in
  `internal/analyzer`.

## Commit

Define leg fit and roles in the glossary

The glossary still described Build grade as one price-only score, which no longer matches a slip that shows a leg's fit
beside its standalone price. Spelling out fit and role keeps the shared vocabulary aligned with the analyzer.
