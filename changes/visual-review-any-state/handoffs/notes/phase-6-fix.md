## Done

- Clarified the enforcement section of `docs/concepts/phone-ui.md`: a stale allowance fails only when its scenario ran, while `--stage` and `--scenarios` report out-of-selection allowances as not checked.
- The doc now matches the audit's existing scoped-staleness and `notChecked` reporting behavior.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

docs(phone-ui): explain scoped allowance staleness

The enforcement doc said every unmatched allowance fails as stale, which no longer matched narrowed audit runs. It now says out-of-selection allowances are reported as not checked and only stale allowances whose scenario ran fail.
