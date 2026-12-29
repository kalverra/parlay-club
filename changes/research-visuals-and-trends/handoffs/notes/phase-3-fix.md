## Done

- Correlated trend arrows now stay flat whenever the formatted delta renders as zero at display precision (`0`, `0%`, `+0.0%`, `+0.0`), so rows never show an arrow beside a zero delta; unit tests cover a small whole-number delta and percent/decimal zero forms.
- Preserved the prior round's fixes: metric-formatted recent/season/delta strings with handler assertions, removed dead view fields, reachable own-line tick tooltip, and updated `docs/reference/routes.md` for the shipped rendering and `?window=l5|l10|season`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 3 remains complete; no new constraints for later work.

## Commit

fix(research): hide trend arrows on zero deltas

A metric's relative trend threshold could flag a move larger than the display precision, leaving an arrow beside `0` or `+0.0%`. Checking the formatted delta before assigning a direction keeps the arrow consistent with what the row actually shows.
